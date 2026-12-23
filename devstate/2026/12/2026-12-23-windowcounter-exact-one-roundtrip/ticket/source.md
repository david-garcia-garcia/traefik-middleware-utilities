# windowcounter: Take y Peek exactos en un solo viaje a Redis

issueHost: local

Petición: proponer un PR que mejore el Take y el Peek exactos (`sync_rate` 0), y asegurarse de medirlo.

Contexto acordado antes: hoy cada Take exacto hace dos viajes (EVALSHA más GET de la ventana anterior) y cada Peek exacto dos GET. Take puede leer las dos ventanas en el mismo script; Peek, con un MGET. El modo buffered queda para otro PR. Medir compilado y en Yaegi, contra Redis, Valkey y Dragonfly (con y sin `--num_shards=1`).
