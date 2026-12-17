# Test coverage

1. [hard] Edge case untested — `simpleredis/commands.go:62` — `SetNX` ramifica `len(values) != 1` a `(false, redis:issue?)` (diseño: wrong length); `TestSetNXNonOKStatusIsIssue` y `TestSetNXIntegerReplyIsIssue` cubren payload inesperado, no aridad, y `TestVerbArityMismatchIsIssueAndPooled` no llama `SetNX` — revertir el `if` deja esos tests verdes
   Quote:
      ```
      if len(values) != 1 {
      	return false, errIssue
      }
      test: (none)
      ```
   Fix: Afirmar que `SetNX` ante `*0\r\n` (y `*2` con primer slot `OK`) devuelve `(false, redis:issue?)`
   Status: done
   Argument: `TestSetNXArityMismatchIsIssue` in `simpleredis/zzz_commands_test.go` asserts `*0` and `*2` with first slot OK return `(false, redis:issue?)`.
