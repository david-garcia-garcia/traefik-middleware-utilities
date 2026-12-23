# Deviations

- [x] taken  TTL vía Eval (`assertLiveTTLPositive`) en vez de PTTL
  Asked: Live E2E afirma «TTL is set (PTTL > 0)».
  Instead: el helper live existente `assertLiveTTLPositive` (`TTL` segundos vía Eval).
  Owner: `simpleredis/zzz_simpleredis_e2e_test.go` (`assertLiveTTLPositive`)
  Why: honrar PTTL añade un verbo público o un comando crudo; el cliente no tiene PTTL; el helper ya prueba expiry > 0 en Set/Expire/MSetEX. El job (TTL puesto) sobrevive.
  By: explore
  Requester: not asked
