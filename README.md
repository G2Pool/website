# G2Pool Website

Zero-JavaScript Go website for [g2pool.org](https://g2pool.org).

- `/` shows live Mainnet Alpha and Testnet Alpha stats polled from `g2pool-observer` JSON APIs.
- `/guide` and `/architecture` sync automatically from `G2Pool/G2Pool` (`main` branch) over HTTPS using conditional `ETag` requests, including all referenced doc images and `g2pool.png`.
- Synced files are cached on disk (`--cache-dir`) so restarts succeed even if GitHub is temporarily unreachable. Send `SIGUSR1` to trigger an immediate doc sync.

## Build and run

```sh
go build -o g2pool-site .
./g2pool-site \
  --listen 127.0.0.1:8086 \
  --main-observer http://127.0.0.1:8082 \
  --main-url https://main.alpha.g2pool.org \
  --test-observer http://127.0.0.1:8083 \
  --test-url https://test.alpha.g2pool.org
```
