# Test coverage

1. [hard] Critical path unproven — `answerwriter/writer.go:93` — a kept-alive server test passed without the clear, so only a fake writer proved it
   Fix: Prove it on a real server with a handler in front that writes after the deadline
   Status: done
   Argument: `TestServer_MiddlewareInFrontWritesAfterTheDeadline` fails without the clear, compiled and under Yaegi. The tests also fail without the flush.
