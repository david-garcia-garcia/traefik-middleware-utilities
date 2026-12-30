## Purpose

Write one response that a middleware sends itself under a write deadline, and tell the caller whether the client received it. The library does not log, does not choose the timeout, and is not used for the next handler.

## Requirements

### Requirement: The deadline covers one response
`New(client, timeout)` SHALL return a `Writer` that implements `http.ResponseWriter` over `client`. The first `WriteHeader`, or a `Write` without one, SHALL send the status and then set the write deadline of the client connection to `timeout` from that moment. Later `WriteHeader` calls SHALL be ignored. When `timeout` is zero or less, or the client writer does not support write deadlines, the response SHALL be written without a deadline.

#### Scenario: A client that does not read
- **WHEN** a client sends a request and never reads the response, over HTTP/1.1, or over HTTP/2 with a stream window of 0
- **THEN** the request ends when the deadline passes
- **AND** `Finish` returns `CutTimeout`

#### Scenario: No timeout
- **WHEN** `timeout` is zero or less
- **THEN** the writer neither sets nor clears a deadline

### Requirement: Finish reports the outcome and releases the deadline
`Finish` SHALL flush the response inside the deadline. When the response is complete it SHALL clear the deadline the writer set and return an empty string. When it is not, it SHALL keep the deadline and return `CutTimeout` if the deadline had passed, otherwise `CutClosed`. When nothing was written it SHALL send nothing and return an empty string. A client writer that cannot flush SHALL count as complete.

#### Scenario: A middleware in front writes later
- **WHEN** `Finish` returned an empty string
- **AND** a handler in front writes on the same response after the deadline
- **THEN** the client receives those bytes

#### Scenario: The client left
- **WHEN** a write fails before the deadline
- **THEN** `Finish` returns `CutClosed`

### Requirement: Write hides client errors
`Write` SHALL return the full length and a nil error. After the first failure it SHALL drop what is written.

#### Scenario: Writes after a failure
- **WHEN** a write to the client failed
- **AND** the caller writes again
- **THEN** the call succeeds and nothing is sent to the client

### Requirement: Controller reaches the client connection
A `Writer` SHALL have an `Unwrap` method that returns the client writer, so `http.NewResponseController` reaches the client connection. `Controller(rw)` SHALL return the response controller of the client writer when `rw` is a `Writer`, and of `rw` otherwise. It SHALL work when Yaegi interprets the package.

#### Scenario: Interpreted by Yaegi
- **WHEN** the package runs under Yaegi with the standard library symbols only
- **THEN** `http.NewResponseController` of a `Writer` can set a read deadline on the client connection
