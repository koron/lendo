# lendo

[![PkgGoDev](https://pkg.go.dev/badge/github.com/koron/lendo)](https://pkg.go.dev/github.com/koron/lendo)
[![Actions/Go](https://github.com/koron/lendo/actions/workflows/go.yml/badge.svg)](https://github.com/koron/lendo/actions/workflows/go.yml)

[English](README.md) | 日本語

`lendo`（「sudo、レンドー」）は、指定したユーザーに対して、指定したコマンドの `sudo` 実行を**一時的に**許可し、実行回数・時間・lendoプロセス終了のいずれかで自動的に許可を取り消す CLI ツールです。

AI が提案した一時的な `sudo` 権限付与を、人間が内容を確認して実行する「ワンクッション（承認ゲート）」として使うことを想定しています。コマンドラインから「誰に・何を・誰として・何回・どのくらい貸すか」が一目で分かるように設計されています。

## インストール

Go 1.25 以降が必要です。

```sh
go install github.com/koron/lendo@latest
```

または、リポジトリをクローンしてビルドします。

```sh
git clone https://github.com/koron/lendo.git
cd lendo
make build   # _build/ にバイナリが生成されます
```

## 使い方

```text
lendo [-runas <user>] [-limit <count>] [-timeout <duration>] <target-user> <command-path>
```

### 引数

| 引数 | 説明 |
| --- | --- |
| `<target-user>` | `sudo` の実行を一時的に許可する対象ユーザー名（例: `ai-audit`） |
| `<command-path>` | 許可するコマンドの**フルパス**（例: `/usr/sbin/service`）。実在する実行可能ファイルであることが確認されます |

### フラグ

短縮フラグは設けず、意味が明確な長いフラグ名のみを受け付けます。

| フラグ | デフォルト | 説明 |
| --- | --- | --- |
| `-runas <user>` | `root` | 実行ユーザー（`sudo -u` 相当の実行先） |
| `-limit <count>` | `1` | 許可する実行回数。`1` 以上。デフォルトは使い切り |
| `-timeout <duration>` | `100s` | 失効までの相対時間。`time.ParseDuration` 互換（例: `100s`, `3m`）。未実行時のフェイルセーフとして機能します |

### 例

`ai-audit` ユーザーに `/usr/sbin/service` の `sudo` 実行を 1 回だけ、100 秒間許可します。

```sh
sudo lendo ai-audit /usr/sbin/service
```

`deploy` ユーザーに `/usr/local/bin/backup.sh` を `www-data` として 3 回まで、5 分間許可します。

```sh
sudo lendo -runas www-data -limit 3 -timeout 5m deploy /usr/local/bin/backup.sh
```

`lendo` 自体はコマンドを実行しません。許可期間中に対象ユーザーが通常の `sudo` でコマンドを実行できます。`lendo` が終了すると許可は取り消されます。

## 前提条件

`lendo` を実行できるのは root（または `sudoers` への書き込みと `visudo` 実行ができるユーザー）です。起動時に以下を確認し、満たしていなければエラーで終了します。

- `/etc` または `/usr/local/etc` に `sudoers` と `sudoers.d` が同じディレクトリに存在する
- `sudoers` に `@includedir <sudoers.d のパス>` または `#includedir <sudoers.d のパス>` の行がある
- `sudo` が `/usr/bin` または `/usr/local/bin` にある
- `visudo` が `/usr/sbin` または `/usr/local/sbin` にある
- Linux の場合、`journalctl` が `/usr/bin` にある（実行回数の監視に使用）

## 仕組み

1. **検証とルール反映** — 引数と `<command-path>`（フルパス・実行可能ファイル）を検証し、一時的な `sudoers` ルール（例: `ai-audit ALL=(root) NOPASSWD: /usr/sbin/service`）を生成します。`visudo -cqf` で構文検証してから `sudoers.d` に配置します。
2. **実行監視と待機** — システムログを監視し、`<target-user>` による `<command-path>` の `sudo` 実行を検知して残り回数をカウントダウンします。並行して `-timeout` の経過と `SIGINT` / `SIGTERM` を待ちます。Linux では journald（`journalctl -f`）を、非 Linux では `/var/log/auth.log`（EOF から）を監視します。
3. **失効とクリーンアップ** — `-limit` 回の実行を検知した時点、または `-timeout` が経過した時点（いずれか早い方）で一時ルールを削除して終了します。シグナル受信時も削除します。異常終了で残った一時ファイル（`lendo-<pid>` / `.lendo-<pid>`）は、次回の起動時に PID が死んでいるものとして回収されます。

コマンドの妥当性・安全性の判断は、コマンドを実行する人間が行う前提で、ツール側では自動判定しません。実行可能ファイルの存在確認と `sudoers` 構文の健全性に責務を絞っています。

設計の詳細は [DESIGN.md](DESIGN.md)（日本語版: [DESIGN_ja.md](DESIGN_ja.md)）を参照してください。

## 開発

```sh
make build        # ビルド（_build/ に出力）
make test         # テスト
make vet          # go vet
make checkall     # vet + staticcheck
make clean        # _build/、tmp/、tags を削除
```

## ライセンス

[MIT](LICENSE)
