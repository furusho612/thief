# Go ツールチェインを go1.27.5 に、golang.org/x/net を v0.64.0 に更新する

- Created: 2026-12-15
- Model: DeepSeek V4.1 Flash 1214
- Completed: 2026-12-15

## 背景

2026-12-15 の `mise run backend:vuln` は 6 件の脆弱性 (GO-2026-7052、GO-2026-7051、GO-2026-7049、GO-2026-7039、GO-2026-7038、GO-2026-7037) を報告し、`mise run check` が失敗する。

現在のバージョンは、`mise.toml` の `[tools].go` が `1.27.4`、`backend/go.mod` の `toolchain` 行が `go1.27.4`、`golang.org/x/net` が `v0.62.0 // indirect` である。`golang.org/x/net` は backend から直接 import されておらず、Datadog や Google Cloud の依存を経由して使われる間接依存である。

- GO-2026-7052 (net/http/httputil) と GO-2026-7051 (net/http の IDNA) は、標準ライブラリの go1.27.5 とモジュール `golang.org/x/net` の v0.64.0 の両方で修正される。`Found in` は `golang.org/x/net@v0.62.0` と標準ライブラリの両方に現れるため、go と x/net の両方を更新する必要がある。
- GO-2026-7049、GO-2026-7039、GO-2026-7038、GO-2026-7037 は go1.27.5 の標準ライブラリで修正される。

`AGENTS.md` の「backend ビルドと CI」は、`mise.toml` の `[tools].go` と `backend/go.mod` の `toolchain` 行を同一バージョンへ同時に更新することを定めている (issue 0145)。

## 目的

go ツールチェインと `golang.org/x/net` を更新して、`mise run backend:vuln` が影響する脆弱性 0 件で終了し、`mise run check` が通過する状態に戻す。

## 対応方針

`mise.toml` の `[tools].go` と `backend/go.mod` の `toolchain` 行を go1.27.5 に揃え、`golang.org/x/net` を v0.64.0 に更新する。
`mise run backend:vuln` が影響する脆弱性 0 件で終了し、`mise run check` が通過することを確認する。

## 設計判断

- `mise.toml` の `[tools].go` を `1.27.5` に、`backend/go.mod` の `toolchain` 行を `go1.27.5` に同時に更新する。
- `backend` で `go get golang.org/x/net@v0.64.0` を実行し、`go mod tidy` で `go.mod` と `go.sum` を整理する。x/net は `// indirect` のままにする。
- `mise install` で go1.27.5 を導入し、`mise run backend:vuln` を実行して影響する脆弱性が 0 件で終了コード 0 になることを確認する。
- go だけを更新し、`golang.org/x/net` を v0.62.0 のままにする案は採らない。x/net のモジュールに由来する GO-2026-7052 と GO-2026-7051 が残り、`mise run backend:vuln` が失敗し続けるためである。
- `golang.org/x/net` だけを更新する案は採らない。標準ライブラリに由来する 4 件が残るためである。
- `golang.org/x/net` を v0.63.0 にする案は採らない。修正版は v0.64.0 であり、v0.63.0 では 2 件が残る。
- `backend/go.mod` の `go` ディレクティブは変更しない (現在の `go 1.27.0` のまま)。
- `docs/issues/closed/0258` の WAF の IP Set 表示は、この issue を先に取り込むことで `mise run check` を通過した状態で完了できる。0258 の変更とは独立している。

## 完了条件

- `mise.toml` の `[tools].go` が `1.27.5` である。
- `backend/go.mod` の `toolchain` 行が `go1.27.5` である。
- `backend/go.mod` の `golang.org/x/net` が `v0.64.0` で `// indirect` のままである。
- `mise run backend:vuln` の終了コードが 0 で、影響する脆弱性が 0 件と報告される。
- macOS 上で `mise run check` が通る。
- `CHANGES.md` の `## develop` の `### misc` に、Go ツールチェインと `golang.org/x/net` の更新を説明するエントリを 1 つ追加し、変更内容の次の行に 2 文字分インデントした担当者行 `  - @sfuruya0612` を置く。
- 扱わない範囲: go1.27.5 以外の Go の変更、`golang.org/x/net` 以外の依存の更新、`backend/go.mod` の `go` ディレクティブの変更、CHANGES.md の既存エントリの並びの修正。

## 関連

- docs/issues/closed/0231: 同じ手順で go と x/net を更新した前例。
- docs/issues/closed/0258: `mise run check` がこの更新を前提に通過する。

## 解決方法

- `mise.toml` の `[tools].go` を `1.27.4` から `1.27.5` に、`backend/go.mod` の `toolchain` 行を `go1.27.4` から `go1.27.5` に同時に更新した。
- `mise install go@1.27.5` で go1.27.5 を導入した。
- `backend` で `mise exec -- go get golang.org/x/net@v0.64.0` を実行し、`mise run backend:tidy` で `go.mod` と `go.sum` を整理した。`golang.org/x/net` は `v0.64.0 // indirect` のままである。あわせて、`golang.org/x/net` v0.64.0 が要求するため `golang.org/x/crypto` が `v0.59.0` から `v0.60.0` (`// indirect`) に上がった。
- `mise run backend:vuln` を実行し、影響する脆弱性が 0 件で終了コード 0 になることを確認した。6 件 (GO-2026-7052、7051、7049、7039、7038、7037) は解消した。
- `mise run check` を実行し、fmt、lint、vuln、test のすべてが通過することを確認した。
- `CHANGES.md` の `## develop` の `### misc` の先頭にエントリを追加した。
