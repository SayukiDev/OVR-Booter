# OVR Booter

事前に登録したアプリを、SteamVR のダッシュボードから起動・停止するランチャーです。

> [!NOTE]
> 作者が個人で使うために作っているソフトウェアです。無保証で、動作の保証やサポートはありません。利用は自己責任でお願いします。

- デスクトップのウィンドウは 4 つのタブです: 「アプリ」(実行状態と起動・停止)、「アプリの登録」(登録と詳細な設定)、「ログ」、「設定」。
- 「アプリの登録」でアプリを登録します。登録は 2 種類: コマンドライン、またはインストール済みのアプリ (Linux は `.desktop`、Windows はスタートメニュー) から選択。 「コマンドを追加」はファイル選択ダイアログで実行ファイルを選べます (キャンセルすると空のカードになり、コマンドラインを手で書けます)。作業ディレクトリが空のときは、コマンドが絶対パスならそのファイルのあるフォルダ、そうでなければホームで起動します。
- SteamVR のダッシュボードに「OVR Booter」タブが追加され、タイルを押すと起動、実行中なら停止します。
- アプリごとの設定
  - **自動的に起動する**: 手で起動しなくても、選んだタイミングで起動します。
    - **SteamVR に接続したあと** (既定): OVR Booter が SteamVR に接続してから起動します。SteamVR が起動していない間は起動しません。
    - **Booter の起動時**: OVR Booter が起動した時点で起動します (SteamVR の有無は問いません)。
  - **起動を遅らせる**: 自動的に起動するとき、上のタイミングから指定した秒数 (最大 3600) だけ待って起動します。待っている間は「アプリ」タブやダッシュボードから、今すぐ起動するか取り消せます。
  - **別プロセスで起動する**: ON なら OVR Booter を終了しても動き続けます。OFF なら OVR Booter の終了 (異常終了を含む) と一緒に必ず停止します。
- **SteamVR と一緒に起動する**: SteamVR の起動時に OVR Booter を自動的に起動します (設定ページ、既定は OFF)。
- SteamVR が終了すると OVR Booter も終了します。
- **接続が切れたら終了する**: SteamVR から起動された場合に、SteamVR のクラッシュなどで接続がエラーで切れると OVR Booter を終了します (設定ページ、既定は ON)。OFF のときや手動で起動したときは、SteamVR を待ち直します。
- **接続が切れたらアプリを停止する**: SteamVR のクラッシュなどで接続が切れても OVR Booter が動き続けるときに、起動中のアプリを停止します (設定ページ、既定は OFF)。別プロセスで起動したアプリと、Booter の起動時に自動起動するアプリは停止しません。もう一度接続すると、自動起動のアプリを起動し直します。

## 実行とビルド

```sh
go run .                       # 開発
go run . -overlay-preview      # ダッシュボードのパネルをデスクトップのウィンドウでも表示
go test ./...
go run ./scripts/build         # 配布物を dist/<os>-<arch>/ に作る
go run ./scripts/build --format deb       # Debian パッケージだけ
go run ./scripts/build --format deb,rpm   # 複数はカンマ区切り
go run ./scripts/build --format arch      # Arch Linux のパッケージ (*.pkg.tar.zst)
go run ./scripts/build --installer        # Windows のインストーラーも作る (Windows 上で。NSIS は自動で取得)
```

配布物のビルドは必ず `scripts/build` で行います。`mygo build` はこのスクリプトの中で、`go.mod` と同じ版の CLI を使って実行されるので、直接は呼びません。

フラグ: `-vr` (SteamVR からの起動。ウィンドウを出さず通知領域に常駐)、`-quit` (起動中のインスタンスを終了)。

設定とログは `~/.config/OVR-Booter/` (Windows は `%APPDATA%\OVR-Booter\`) にあります。

対応: linux/amd64、windows/amd64。cgo は不要です。

## ライセンス

OpenVR のバインディング [openvr-go](https://github.com/SayukiDev/openvr-go) が AGPL-3.0-only のため、本アプリも AGPL-3.0-only です。全文は [LICENSE](LICENSE) にあります。

本ソフトウェアは無保証です。法律で認められる限り、作者は利用によって生じたいかなる損害についても責任を負いません (AGPL-3.0 の第 15 条・第 16 条)。
