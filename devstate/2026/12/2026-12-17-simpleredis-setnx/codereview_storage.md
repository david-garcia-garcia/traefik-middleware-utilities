# Storage

## Stored data model
- Redis: `SetNX` escribe en el motor `SET name data NX EX duration` sobre la clave `name` que pasa el llamador. Si la clave no existe, el motor guarda `data` con caducidad `EX`; si ya existe, no hay escritura.
