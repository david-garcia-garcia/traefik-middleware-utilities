// Package windowcounter is a Yaegi-safe sliding-window hit counter on SimpleRedis.
package windowcounter

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// minSyncRate is Kong Advanced's floor for a positive sync interval.
const minSyncRate = 20 * time.Millisecond

// flushBatchKeys is how many window keys one flush EVAL carries. The spec ceiling is 1024 keys per EVAL (as for MSetEX).
const flushBatchKeys = 256

// flushErrorSlotPrefix marks a flush reply slot whose key failed in the script; the rest of the slot is the engine message.
const flushErrorSlotPrefix = "err:"

// flushBatchScript is Kong's INCRBY + EXPIREAT-if-new for every key in KEYS; ARGV holds (delta, expireAt) pairs in KEYS order.
// Each key runs under redis.pcall and gets one reply slot: its INCRBY result, or "err:<message>" when its INCRBY failed, so a
// failing key neither fails nor re-sends the keys the script already applied. A key whose INCRBY applied counts as applied even
// if its EXPIREAT fails, since retrying it would count it twice. KEYS must list every key (Dragonfly); a numeric for over #KEYS,
// no unpack or table.maxn.
const flushBatchScript = `local out = {}
for i = 1, #KEYS do
  local exists = redis.pcall("exists", KEYS[i])
  local value = redis.pcall("incrby", KEYS[i], ARGV[2 * i - 1])
  if type(value) == "table" then
    value = "err:" .. tostring(value.err)
  elseif exists == 0 then
    redis.pcall("expireat", KEYS[i], ARGV[2 * i])
  end
  out[i] = value
end
return out`

// takeExactScript INCRs the current window KEYS[1], EXPIREs it if it has no TTL, and returns that count and the previous
// window KEYS[2], whose slot is nil when the key is missing. KEYS must list both keys (Dragonfly).
const takeExactScript = `local n = redis.call("INCR", KEYS[1])
if redis.call("PTTL", KEYS[1]) < 0 then
  redis.call("EXPIRE", KEYS[1], ARGV[1])
end
return {n, redis.call("GET", KEYS[2])}`

// flushBatchScriptDigest is Redis sha1hex of flushBatchScript, computed once at package init.
var flushBatchScriptDigest = simpleredis.ScriptSHA1Hex(flushBatchScript)

// takeExactScriptDigest is Redis sha1hex of takeExactScript, computed once at package init.
var takeExactScriptDigest = simpleredis.ScriptSHA1Hex(takeExactScript)

// Limiter admits hits on opaque keys against a sliding Redis window. Local memory is only the sync_rate buffer.
type Limiter struct {
	redis    *simpleredis.SimpleRedis
	syncRate time.Duration
	now      func() time.Time

	mu         sync.Mutex
	windows    map[string]*windowState
	dirty      map[string]*windowState // windows with a localDelta to flush
	expiry     map[int64][]string      // window keys by expireAt second; 0 is due at the next flush
	closed     bool
	stopping   bool // true while stopFlushAndWait has detached the timer and is waiting for an in-flight tick
	flushTimer *time.Timer
	flushBusy  sync.WaitGroup // 1 while a timer is armed or flushAfterTick is running

	lastOutageErr error     // last failed flush or GET; buffered Take/Peek skip Redis for one sync_rate after lastOutageAt
	lastOutageAt  time.Time // when lastOutageErr was stored; Take/Peek retry Redis once sync_rate has passed
	outageSince   time.Time // when the first failure of the current outage was stored; zero while lastOutageErr is nil
}

// windowState is the buffered count for one Redis window key.
type windowState struct {
	redisKnown int64
	localDelta int64
	expireAt   int64
	flushDelta int64 // amount copied for an in-flight EVAL; 0 means none
	// previousGetAt is when buffered Take last GET this key as the previous window; zero means never.
	previousGetAt time.Time
	// unread is true when the buffer was seeded during a Redis outage without a GET (redisKnown is 0,
	// not the shared count). The next Take/Peek that may contact Redis GETs it; a GET or flush clears it.
	unread bool
}

// New builds a limiter on a SimpleRedis from simpleredis.New. Negative syncRate fails. Positive values below 20ms floor to 20ms. Zero is exact (one EVAL every Take and one MGET every Peek, Redis errors on that call). Positive syncRate buffers locally; a Redis outage keeps this instance's limit with a nil error and Redis is retried after one sync_rate.
func New(redis *simpleredis.SimpleRedis, syncRate time.Duration) (*Limiter, error) {
	if redis == nil {
		return nil, errors.New("windowcounter: redis is required")
	}
	if syncRate < 0 {
		return nil, errors.New("windowcounter: sync_rate must not be negative")
	}
	if syncRate > 0 && syncRate < minSyncRate {
		syncRate = minSyncRate
	}
	limiter := &Limiter{
		redis:    redis,
		syncRate: syncRate,
		now:      time.Now,
		windows:  map[string]*windowState{},
		dirty:    map[string]*windowState{},
		expiry:   map[int64][]string{},
	}
	if syncRate > 0 {
		limiter.startFlushLocked()
	}
	return limiter, nil
}

// SetNowForTest replaces the clock. Production callers must not use this.
func (l *Limiter) SetNowForTest(now func() time.Time) {
	if now == nil {
		l.now = time.Now
		return
	}
	l.now = now
}

// slidingWindow is the Redis keys, previous-window weight, and TTL for one Take or Peek, plus the clock reading and the
// whole-second window that fixed them, so the Status of that call uses the same instant.
type slidingWindow struct {
	currentKey  string
	previousKey string
	weight      float64
	ttlSec      int64
	expireAt    int64
	now         time.Time
	windowSec   int64
	windowStart int64
}

// slidingAt builds the current and previous window keys and the previous-window weight.
func (l *Limiter) slidingAt(key string, window time.Duration) (slidingWindow, error) {
	// Reject sub-second and fractional-second windows; do not truncate into buckets.
	if window < time.Second {
		return slidingWindow{}, errors.New("windowcounter: window must be at least one second")
	}
	if window%time.Second != 0 {
		return slidingWindow{}, errors.New("windowcounter: window must be a whole number of seconds")
	}
	windowSec := int64(window / time.Second)
	// Window keys are whole seconds; the previous-window weight keeps the clock's fraction of a second.
	now := l.now()
	windowStart := now.Unix() / windowSec * windowSec
	previousStart := windowStart - windowSec
	ttlSec := 2 * windowSec
	return slidingWindow{
		currentKey:  redisWindowKey(key, windowStart),
		previousKey: redisWindowKey(key, previousStart),
		weight:      weightAt(time.Duration(now.UnixNano()-windowStart*int64(time.Second)), windowSec),
		ttlSec:      ttlSec,
		expireAt:    windowStart + ttlSec,
		now:         now,
		windowSec:   windowSec,
		windowStart: windowStart,
	}, nil
}

// weightAt is the previous window's weight elapsed into a window of windowSec seconds: 1 - elapsed/window, never below 0.
// elapsed must not be rounded down to whole seconds: that counts up to one second too much of the previous window, which holds
// a steady rate to limit/(window+1s). slidingAt and the retry-after search share it, so the retry rule is the admission rule.
func weightAt(elapsed time.Duration, windowSec int64) float64 {
	weight := 1 - float64(elapsed)/(float64(windowSec)*float64(time.Second))
	if weight < 0 {
		weight = 0
	}
	return weight
}

// Take counts one hit on key against limit and window, then returns its Status: whether it is allowed, the sliding estimate,
// and the window values for rate-limit headers. The Status is the zero value when the error is non-nil.
func (l *Limiter) Take(ctx context.Context, key string, limit int64, window time.Duration) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	sliding, err := l.slidingAt(key, window)
	if err != nil {
		return Status{}, err
	}
	if l.syncRate == 0 {
		return l.takeExact(ctx, sliding, limit)
	}
	return l.takeBuffered(ctx, sliding, limit)
}

// Peek returns the Status of already-used occupancy without recording a hit: Allowed is whether occupancy is at or under
// limit, not whether the next Take would admit. The Status is the zero value when the error is non-nil.
func (l *Limiter) Peek(ctx context.Context, key string, limit int64, window time.Duration) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	sliding, err := l.slidingAt(key, window)
	if err != nil {
		return Status{}, err
	}
	if l.syncRate == 0 {
		return l.peekExact(ctx, sliding, limit)
	}
	return l.peekBuffered(ctx, sliding, limit)
}

// Allow is an alias for Take for callers who prefer Allow.
func (l *Limiter) Allow(ctx context.Context, key string, limit int64, window time.Duration) (Status, error) {
	return l.Take(ctx, key, limit, window)
}

// takeExact counts the hit and reads both windows in one EVAL, then builds the Status from both counts.
func (l *Limiter) takeExact(ctx context.Context, sliding slidingWindow, limit int64) (Status, error) {
	values, err := l.redis.Eval(ctx, takeExactScript, takeExactScriptDigest, []string{sliding.currentKey, sliding.previousKey}, []string{
		strconv.FormatInt(sliding.ttlSec, 10),
	})
	if err != nil {
		return Status{}, err
	}
	return statusFromWindowSlots(sliding, limit, values)
}

// takeBuffered admits from redis_known + local_delta and leaves Redis to the flush ticker.
// During a Redis outage it keeps this instance's limit and returns a nil error. A caller that cancels during a GET gets
// its own error and counts no hit.
func (l *Limiter) takeBuffered(ctx context.Context, sliding slidingWindow, limit int64) (Status, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	currentState, err := l.windowLocked(ctx, sliding.currentKey, sliding.expireAt)
	if err != nil {
		return Status{}, err
	}
	previous, err := l.takeBufferedPreviousLocked(ctx, sliding.previousKey)
	if err != nil {
		return Status{}, err
	}
	if currentState.localDelta == 0 {
		l.dirty[sliding.currentKey] = currentState
	}
	currentState.localDelta++
	current := currentState.redisKnown + currentState.localDelta
	return newStatus(sliding, limit, current, previous), nil
}

// peekExact reads both windows in one MGET without INCR or EXPIRE, then builds the Status from both counts.
func (l *Limiter) peekExact(ctx context.Context, sliding slidingWindow, limit int64) (Status, error) {
	values, err := l.redis.MGet(ctx, []string{sliding.currentKey, sliding.previousKey})
	if err != nil {
		return Status{}, err
	}
	return statusFromWindowSlots(sliding, limit, values)
}

// statusFromWindowSlots builds the Status of an exact Take or Peek from its reply: the current then the previous window count.
func statusFromWindowSlots(sliding slidingWindow, limit int64, slots [][]byte) (Status, error) {
	if len(slots) != 2 {
		return Status{}, errors.New(simpleredis.RedisIssue)
	}
	current, err := parseCountSlot(slots[0])
	if err != nil {
		return Status{}, err
	}
	previous, err := parseCountSlot(slots[1])
	if err != nil {
		return Status{}, err
	}
	return newStatus(sliding, limit, current, previous), nil
}

// parseCountSlot reads one window count from a reply slot. A nil slot is a missing key and counts as zero.
func parseCountSlot(slot []byte) (int64, error) {
	if slot == nil {
		return 0, nil
	}
	return parseEvalIntSlot(string(slot))
}

// peekBuffered reads redis_known + local_delta under the Take lock without incrementing.
func (l *Limiter) peekBuffered(ctx context.Context, sliding slidingWindow, limit int64) (Status, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	current, err := l.peekCountLocked(ctx, sliding.currentKey, sliding.expireAt)
	if err != nil {
		return Status{}, err
	}
	previous, err := l.bufferedCountLocked(ctx, sliding.previousKey)
	if err != nil {
		return Status{}, err
	}
	return newStatus(sliding, limit, current, previous), nil
}

// peekCountLocked returns redis_known + local_delta without incrementing. GET only on first sight of
// redisKey, or for a buffer seeded during an outage once Redis may be contacted again.
func (l *Limiter) peekCountLocked(ctx context.Context, redisKey string, expireAt int64) (int64, error) {
	state := l.windows[redisKey]
	if state != nil {
		// Already in the buffer: do not GET just because localDelta is 0.
		if expireAt > state.expireAt {
			l.setExpireLocked(redisKey, state, expireAt)
		}
		if !needsReadLocked(state) {
			return state.redisKnown + state.localDelta, nil
		}
	}
	count, _, err := l.readCountLocked(ctx, redisKey, expireAt)
	return count, err
}

// windowLocked returns the buffer for a Redis key, GET-refreshing redis_known while localDelta is 0.
func (l *Limiter) windowLocked(ctx context.Context, redisKey string, expireAt int64) (*windowState, error) {
	state := l.windows[redisKey]
	if state != nil {
		if expireAt > state.expireAt {
			l.setExpireLocked(redisKey, state, expireAt)
		}
		if state.localDelta != 0 {
			return state, nil
		}
	}
	if _, _, err := l.readCountLocked(ctx, redisKey, expireAt); err != nil {
		return nil, err
	}
	return l.windows[redisKey], nil
}

// takeBufferedPreviousLocked is redis_known + local_delta for previous on Take.
// Other instances may flush into this key after this instance's last flush (Sleep order, or
// their sync_rate tick after the window roll). Take GETs it the first time it is used as previous,
// then at most once per sync_rate, so the refresh cadence matches the current window (one GET per
// flush cycle) instead of one GET per Take. While localDelta is greater than 0 the memory count
// wins: Redis does not hold this instance's unflushed delta. The GET drops l.mu like windowLocked.
func (l *Limiter) takeBufferedPreviousLocked(ctx context.Context, redisKey string) (int64, error) {
	now := l.now()
	state := l.windows[redisKey]
	if state != nil && !needsReadLocked(state) {
		refreshed := !state.previousGetAt.IsZero() && now.Sub(state.previousGetAt) < l.syncRate
		if state.localDelta != 0 || refreshed {
			return state.redisKnown + state.localDelta, nil
		}
	}
	count, read, err := l.readCountLocked(ctx, redisKey, 0)
	if read {
		l.windows[redisKey].previousGetAt = now
	}
	return count, err
}

// bufferedCountLocked is redis_known + local_delta, GET-seeding a key the limiter has not read from Redis.
func (l *Limiter) bufferedCountLocked(ctx context.Context, redisKey string) (int64, error) {
	state := l.windows[redisKey]
	if state != nil && !needsReadLocked(state) {
		return state.redisKnown + state.localDelta, nil
	}
	count, _, err := l.readCountLocked(ctx, redisKey, 0)
	return count, err
}

// needsReadLocked is true for a buffer seeded during an outage that holds no local or in-flight delta.
// A buffer with a delta gets the shared count back from its flush EVAL instead.
func needsReadLocked(state *windowState) bool {
	return state.unread && state.localDelta == 0 && state.flushDelta == 0
}

// readCountLocked GETs redisKey into the buffer and returns redis_known + local_delta.
// During a stored outage (one sync_rate after the last failure) it skips Redis. A failed GET stores
// the outage. Either way the key is seeded at zero (unread) so Take/Peek keep this instance's limit.
// read is true only when the GET succeeded. err is non-nil only when the caller canceled the GET: nothing is stored then.
// Caller holds l.mu; the GET drops it.
func (l *Limiter) readCountLocked(ctx context.Context, redisKey string, expireAt int64) (count int64, read bool, err error) {
	if l.skipRedisContactLocked() {
		state := l.seedUnreadWindowLocked(redisKey, expireAt)
		return state.redisKnown + state.localDelta, false, nil
	}
	known, err := l.getCountUnlocked(ctx, redisKey)
	if errors.Is(err, context.Canceled) {
		// The caller left. That says nothing about Redis: no outage, and no zero seed that later callers would count from.
		return 0, false, err
	}
	if err != nil {
		l.rememberOutageLocked(err)
		state := l.seedUnreadWindowLocked(redisKey, expireAt)
		return state.redisKnown + state.localDelta, false, nil
	}
	l.clearOutageLocked()
	state := l.applyGetLocked(redisKey, known, expireAt)
	return state.redisKnown + state.localDelta, true, nil
}

// getCountUnlocked drops l.mu for Redis GET then re-locks. Caller holds l.mu.
func (l *Limiter) getCountUnlocked(ctx context.Context, redisKey string) (int64, error) {
	l.mu.Unlock()
	defer l.mu.Lock()
	return l.getCount(ctx, redisKey)
}

// setExpireLocked sets when a window may be dropped and lists its key under that second. The key stays listed under an
// earlier second too; pruneLocked skips it there. Caller holds l.mu.
func (l *Limiter) setExpireLocked(redisKey string, state *windowState, expireAt int64) {
	state.expireAt = expireAt
	l.expiry[expireAt] = append(l.expiry[expireAt], redisKey)
}

// applyGetLocked stores a GET count. Caller holds l.mu. A concurrent Take's localDelta is kept.
func (l *Limiter) applyGetLocked(redisKey string, known, expireAt int64) *windowState {
	state := l.windows[redisKey]
	if state == nil {
		state = &windowState{redisKnown: known}
		l.windows[redisKey] = state
		l.setExpireLocked(redisKey, state, expireAt)
		return state
	}
	if expireAt > state.expireAt {
		l.setExpireLocked(redisKey, state, expireAt)
	}
	if state.localDelta == 0 {
		state.redisKnown = known
		state.unread = false
	}
	return state
}

// getCount reads a Redis integer. A miss is zero.
func (l *Limiter) getCount(ctx context.Context, redisKey string) (int64, error) {
	raw, err := l.redis.Get(ctx, redisKey)
	return countFromRedisGet(raw, err)
}

// countFromRedisGet turns a GET payload into a window count. A miss, including a wrapped miss, is zero.
func countFromRedisGet(raw []byte, err error) (int64, error) {
	if err != nil {
		if simpleredis.IsMiss(err) {
			return 0, nil
		}
		return 0, err
	}
	n, convErr := strconv.ParseInt(string(raw), 10, 64)
	if convErr != nil {
		return 0, errors.New(simpleredis.RedisIssue)
	}
	return n, nil
}

// Sleep flushes pending deltas then stops the flush ticker. Exact mode is a no-op besides stopping leftover work.
func (l *Limiter) Sleep() {
	_ = l.flushPending(context.Background())
	l.stopFlushAndWait()
}

// Wake starts the flush timer when sync_rate is positive, the limiter is not closed, and Sleep or Close is not waiting for an in-flight tick.
func (l *Limiter) Wake() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.syncRate == 0 || l.flushTimer != nil || l.stopping {
		return
	}
	l.startFlushLocked()
}

// Close stops the ticker after Sleep and refuses to start another. It does not close the injected SimpleRedis.
func (l *Limiter) Close() {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	l.closed = true
	l.mu.Unlock()
	_ = l.flushPending(context.Background())
	l.stopFlushAndWait()
}

// startFlushLocked arms a stdlib AfterFunc timer. Caller holds l.mu except during New.
//
// Why AfterFunc, not go + select on ticker.C and stop: this package is interpreted under Yaegi
// (Traefik plugins and TestYaegi_*). Yaegi v0.16.1's interp._select can miss close(stop) when
// interpreted code selects on a channel from a goroutine started as go method(...). CI Go E2E
// Dragonfly hung 300s on TestYaegiLive_Engines/dragonfly/bufferedTwoClients that way
// (Eval parked in WaitGroup.Wait; flushLoop parked in interp._select). time.AfterFunc is the
// real stdlib timer (Yaegi maps the symbol to time.AfterFunc), so the waiter is not interpreted
// select. Do not use time.Tick.
func (l *Limiter) startFlushLocked() {
	if l.flushTimer != nil {
		return
	}
	l.flushBusy.Add(1)
	l.flushTimer = time.AfterFunc(l.syncRate, l.flushAfterTick)
}

// flushAfterTick EVAL-flushes then re-arms, unless Sleep or Close has stopped the timer.
func (l *Limiter) flushAfterTick() {
	_ = l.flushPending(context.Background())
	l.mu.Lock()
	if l.closed || l.stopping || l.flushTimer == nil {
		l.mu.Unlock()
		l.flushBusy.Done()
		return
	}
	l.flushTimer = time.AfterFunc(l.syncRate, l.flushAfterTick)
	l.mu.Unlock()
}

// stopFlushAndWait stops the flush timer then waits for an in-flight tick. Caller must not hold l.mu.
func (l *Limiter) stopFlushAndWait() {
	l.mu.Lock()
	l.stopping = true
	timer := l.flushTimer
	l.flushTimer = nil
	if timer == nil {
		l.stopping = false
		l.mu.Unlock()
		return
	}
	l.mu.Unlock()
	if timer.Stop() {
		l.flushBusy.Done()
	}
	l.flushBusy.Wait()
	l.mu.Lock()
	l.stopping = false
	l.mu.Unlock()
}

// flushPending EVAL INCRBY + EXPIREAT-if-new for every window with a local delta.
func (l *Limiter) flushPending(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.flushPendingLocked(ctx)
}

// pendingFlush is one window's EVAL snapshot copied under l.mu.
type pendingFlush struct {
	redisKey string
	delta    int64
	expireAt int64
}

// flushPendingLocked copies in-flight deltas, EVALs them in batches of flushBatchKeys without l.mu, then applies each key's
// outcome. Caller holds l.mu. A second flusher skips a key whose flushDelta is set, so a later batch's keys stay in flight
// until their EVAL returns.
func (l *Limiter) flushPendingLocked(ctx context.Context) error {
	// Copy (key, delta, expireAt) and mark in-flight so a second flusher skips this snapshot.
	var pending []pendingFlush
	nowUnix := l.now().Unix()
	for redisKey, state := range l.dirty {
		if state.flushDelta == 0 {
			state.flushDelta = state.localDelta
			pending = append(pending, pendingFlush{
				redisKey: redisKey,
				delta:    state.flushDelta,
				expireAt: state.expireAt,
			})
		}
	}
	var firstErr error
	// EVAL each batch unlocked, then apply each key's slot: applied keys leave pending, failed keys keep localDelta.
	for batchStart := 0; batchStart < len(pending); batchStart += flushBatchKeys {
		batchEnd := batchStart + flushBatchKeys
		if batchEnd > len(pending) {
			batchEnd = len(pending)
		}
		if batchErr := l.flushBatchLocked(ctx, pending[batchStart:batchEnd]); batchErr != nil && firstErr == nil {
			firstErr = batchErr
		}
	}
	l.pruneLocked(nowUnix)
	if firstErr != nil {
		l.rememberOutageLocked(firstErr)
	}
	return firstErr
}

// pruneLocked drops windows whose TTL has passed. It visits only the seconds that are due, not every window. A due window's
// delta goes with it: no estimate reads that window any more, and its flush just failed, so keeping it would grow the buffer
// for as long as Redis is down. Only a window whose EVAL is in flight stays, listed for the next flush. Caller holds l.mu.
func (l *Limiter) pruneLocked(nowUnix int64) {
	var inFlight []string
	for expireAt, redisKeys := range l.expiry {
		if expireAt > nowUnix {
			continue
		}
		delete(l.expiry, expireAt)
		for _, redisKey := range redisKeys {
			state := l.windows[redisKey]
			if state == nil || state.expireAt > nowUnix {
				continue
			}
			if state.flushDelta != 0 {
				inFlight = append(inFlight, redisKey)
				continue
			}
			delete(l.windows, redisKey)
			delete(l.dirty, redisKey)
		}
	}
	if len(inFlight) > 0 {
		l.expiry[0] = inFlight
	}
}

// flushBatchLocked EVALs one batch without l.mu, then applies each key's reply slot. It returns the batch's first failure.
// Caller holds l.mu.
func (l *Limiter) flushBatchLocked(ctx context.Context, batch []pendingFlush) error {
	slots, batchErr := l.flushBatchEvalUnlocked(ctx, batch)
	// A reply without one slot per key cannot be matched to keys, so every key of this batch fails.
	if batchErr == nil && len(slots) != len(batch) {
		batchErr = errors.New(simpleredis.RedisIssue)
	}
	var firstErr error
	for i, job := range batch {
		slotErr := batchErr
		redisCount := int64(0)
		if slotErr == nil {
			redisCount, slotErr = parseFlushSlot(slots[i])
		}
		if slotErr != nil && firstErr == nil {
			firstErr = slotErr
		}
		l.applyFlushOutcomeLocked(job, redisCount, slotErr)
	}
	return firstErr
}

// applyFlushOutcomeLocked applies one key's flush result. Applied: redisKnown = redisCount and localDelta drops by the amount
// sent, keeping hits added while the EVAL was in flight. Failed: localDelta is kept for the next flush. Caller holds l.mu.
func (l *Limiter) applyFlushOutcomeLocked(job pendingFlush, redisCount int64, slotErr error) {
	state := l.dirty[job.redisKey]
	if state == nil {
		return
	}
	state.flushDelta = 0
	if slotErr != nil {
		return
	}
	state.redisKnown = redisCount
	state.unread = false
	state.localDelta -= job.delta
	if state.localDelta == 0 {
		delete(l.dirty, job.redisKey)
	}
	l.clearOutageLocked()
}

// flushBatchEvalUnlocked drops l.mu for one batch flush EVAL then re-locks. batch is the caller's copy, so its KEYS and ARGV
// are built after the unlock. Caller holds l.mu.
func (l *Limiter) flushBatchEvalUnlocked(ctx context.Context, batch []pendingFlush) ([][]byte, error) {
	l.mu.Unlock()
	defer l.mu.Lock()
	keys := make([]string, len(batch))
	args := make([]string, 0, 2*len(batch))
	for i, job := range batch {
		keys[i] = job.redisKey
		args = append(args, strconv.FormatInt(job.delta, 10), strconv.FormatInt(job.expireAt, 10))
	}
	return l.redis.Eval(ctx, flushBatchScript, flushBatchScriptDigest, keys, args)
}

// parseFlushSlot reads one key's slot from a flush batch reply: the INCRBY integer, or the engine error the script reported
// for that key. Any other slot wraps the conversion failure under redis:issue?.
func parseFlushSlot(slot []byte) (int64, error) {
	text := string(slot)
	if strings.HasPrefix(text, flushErrorSlotPrefix) {
		return 0, errors.New(strings.TrimPrefix(text, flushErrorSlotPrefix))
	}
	return parseEvalIntSlot(text)
}

// skipRedisContactLocked is true for one sync_rate after a failed flush or GET. After that the next
// Take/Peek GET probes Redis again, so a node with no pending delta (Peek-only) still recovers.
// A successful GET or flush clears the outage.
func (l *Limiter) skipRedisContactLocked() bool {
	return l.lastOutageErr != nil && l.now().Sub(l.lastOutageAt) < l.syncRate
}

// rememberOutageLocked stores err so buffered Take/Peek skip Redis for one sync_rate instead of retrying GET.
// The first failure after a success also starts the outage that Outage reports.
func (l *Limiter) rememberOutageLocked(err error) {
	now := l.now()
	if l.lastOutageErr == nil {
		l.outageSince = now
	}
	l.lastOutageErr = err
	l.lastOutageAt = now
}

// clearOutageLocked ends the stored outage after a successful GET or flush. Caller holds l.mu.
func (l *Limiter) clearOutageLocked() {
	l.lastOutageErr = nil
	l.outageSince = time.Time{}
}

// Outage reports the Redis outage buffered Take and Peek are riding out: when its first failed flush or GET was
// stored (limiter clock), and the error of the last one. Both are zero once a GET or flush succeeded. It reads the
// outcome of the last Redis call the limiter made and never calls Redis itself, so after Redis recovers it keeps
// reporting the outage until the next flush or GET succeeds. Exact mode (sync_rate zero) returns Redis errors from
// Take and Peek instead and never stores an outage.
func (l *Limiter) Outage() (since time.Time, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.outageSince, l.lastOutageErr
}

// seedUnreadWindowLocked returns the buffer for redisKey, creating a zero unread one if missing.
// It never replaces a buffer another Take created while l.mu was dropped for a GET.
func (l *Limiter) seedUnreadWindowLocked(redisKey string, expireAt int64) *windowState {
	state := l.windows[redisKey]
	if state != nil {
		if expireAt > state.expireAt {
			l.setExpireLocked(redisKey, state, expireAt)
		}
		return state
	}
	state = &windowState{unread: true}
	l.windows[redisKey] = state
	l.setExpireLocked(redisKey, state, expireAt)
	return state
}

// parseEvalIntSlot reads one integer reply slot; a slot that is not an integer wraps the conversion failure under
// redis:issue? so the cause is kept.
func parseEvalIntSlot(slot string) (int64, error) {
	count, err := strconv.ParseInt(slot, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", simpleredis.RedisIssue, err)
	}
	return count, nil
}

// redisWindowKey is {opaqueKey}:{windowStartUnix}.
func redisWindowKey(opaqueKey string, windowStart int64) string {
	return opaqueKey + ":" + strconv.FormatInt(windowStart, 10)
}
