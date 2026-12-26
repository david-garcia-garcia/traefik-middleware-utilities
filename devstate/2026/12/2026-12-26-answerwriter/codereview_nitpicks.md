# Nitpicks

1. [hard] Name for the scope — `answerwriter/writer.go:75` — the comment inherited from the plugin said the next request of a kept-alive connection would inherit the deadline; `net/http` clears it after every request
   Fix: Name what the clear protects
   Status: done
   Argument: The comment names a middleware in front that writes later.
