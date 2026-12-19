# ge - テキストエディター

[English](README.md) | 日本語

`ge` は Go で書かれた、軽量な Emacs 風テキストエディターです。

**ge は拡張可能なエディターではなく、再構成可能なエディターコアです。**

実行時プラグインや設定項目を増やすのではなく、用途に合わせた構成要素をビルド時に組み合わせます。構造が明確で、動作を予測しやすい設計です。

## ワークスペースのモデル

ge は作業環境と画面レイアウトを分けて管理します。**Workspace** は作業環境を表し、複数の **RootTree** を持てます。RootTree はエディターなどの **Leaf** を配置した画面レイアウトです。作業環境とレイアウトは、それぞれ独立して切り替えられます。

## 再構成

ge は用途に合わせたコンポーネントを組み立てられるコアアーキテクチャを備えています。

- **userleaf** — Explorer やメールクライアントなど、ユーザー定義のコンポーネント
- **language** — 構文解析や LSP 連携など、言語固有の機能
- **locale** — ロケール固有の入力とキー処理

これらはプラグインとして実行時に追加するのではなく、ビルド時にエディターへ組み込みます。

## 設計の概要

- **Workspace** は作業環境を表し、関連するディレクトリやリソースをまとめます。
- **RootTree** は Workspace 内の画面レイアウトです。Leaf を配置・分割して、用途別のレイアウトを複数作れます。
- **Leaf** は Editor や Explorer などの機能単位です。各 Leaf が機能と操作を提供し、RootTree が画面上の配置を決めます。

## 機能

### 編集

- Emacs 風の操作感、基本的なテキスト編集、Undo / Redo
- Go、JavaScript（`.js`、`.mjs`、`.cjs`、`.jsx`）、TypeScript（`.ts`、`.mts`、`.cts`）、TSX（`.tsx`）、C（`.c`）、C++（`.cc`、`.cpp`、`.cxx`、`.hpp`、`.hh` など。`.h` は同じディレクトリに C のソースだけがあれば C、それ以外は C++）、PHP（`.php`、`.phtml` など。`<?php ... ?>` の外側のテキストは色付けしない）、HTML（`.html`、`.htm`、`.xhtml`。`<script>` 内は JavaScript、`<style>` 内は CSS として色付け）、CSS（`.css`）、SCSS（`.scss`。`!default` やマップなど SCSS の文法が読めない部分は一部色付けされない）、Markdown（インライン要素を除く）、Org（全ビルドで Tree-sitter 不使用）のシンタックスハイライト
- インタラクティブ検索、ファイル検索。ファイル検索はワークスペースで最後に利用したディレクトリから始まり、`~` と `~user` を展開
- 括弧対応、リージョンのコメント切り替え、カーソル位置の URL を開く
- 関数や Markdown セクションなどの折りたたみ（`C-c @`）
- 大文字小文字の選択範囲を削除し、削除したテキストを kill buffer に保持
- シェルコマンド連携を含む拡張コマンド
- 言語モードがサーバーを提供する場合の LSP 機能（診断、ホバー、定義ジャンプ、補完、参照検索、名前変更、シンボル一覧、整形、コードアクション）

### Workspace とレイアウト

- 複数の Workspace と RootTree、ビューの分割・再配置
- ビューごとのファイルとカーソル位置を含むレイアウトの保存・復元
- バッファを閉じたときのファイル別カーソル位置と折りたたみの保存・復元
- Workspace と RootTree の保存・名前変更
- 以前開いた Workspace を一覧から開き直す（`workspace-open`）。Workspace を閉じるときは保存してから閉じる

### マークと移動

- 記録した場所へ戻るマーク
- マークに Workspace のコンテキストを保持し、編集に合わせて位置を調整

### カスタマイズと移植性

- テーマをカスタマイズ可能
- ビルド環境を含めた移植性のある設計

## Language Server Protocol

LSP 機能を使うには、現在の言語モードに対応する言語サーバーをインストールし、実行ファイルを `PATH` に通してください。Go モードでは `gopls` を使います。JavaScript・TypeScript・TSX モードでは TypeScript の言語サーバーを使います。`PATH` 上の TypeScript が 7 以上なら `tsc --lsp --stdio`、それより古ければ `typescript-language-server`（`typescript` が必要）です。`ESC-x javascript-install-tools`（TypeScript のバッファでは `typescript-install-tools`）で両方を npm 経由でインストールできます。JavaScript と TypeScript のプロジェクトルートは `tsconfig.json`、`jsconfig.json`、`package.json`、`go.mod`、`.git` から判定します。保存時に自動整形されないため、`lsp-format` を実行してください。C・C++ モードでは `clangd` を使います（C と C++ で 1 つのサーバーを共有）。コンパイルフラグは `compile_commands.json` または `compile_flags.txt` から読み込まれます。C・C++ のプロジェクトルートはこれらのファイルと `.clangd`（および `.git`）から判定します。`clangd` と `clang-format` は OS のパッケージマネージャーでインストールしてください（例: `apt install clangd clang-format`、`brew install llvm`）。プロジェクトに `.clang-format`（または `_clang-format`）があれば保存時に `clang-format` で整形し、無ければそのまま保存します（`lsp-format` で clangd による整形も可能）。PHP モードでは Phpactor（`phpactor language-server`）を使います。PHP のプロジェクトルートは `composer.json`、`.phpactor.json`、`.phpactor.yml` から判定します。Phpactor は公式ドキュメントに従ってインストールし（リリースの `phpactor.phar` を `phpactor` という名前で `PATH` に置く）。PHP のバッファはファイルを開いたときと保存のたびに `php -l` で構文チェックし（`ESC-x lint` で即時実行）、結果は言語サーバーの診断と一緒に表示します。`php` が無い場合はエコー行に一度だけ表示します。CSS・SCSS モードでは `vscode-css-language-server --stdio` を使います。`ESC-x css-install-tools`（SCSS のバッファでは `scss-install-tools`）で npm 経由（`vscode-langservers-extracted`）でインストールできます。サーバーは Workspace とプロジェクトルートごとに管理され、Workspace を閉じるか ge を終了すると停止します。

`ESC-x` から実行できるコマンド:

| コマンド | 機能 |
|---|---|
| `lsp-hover` | カーソル位置のシンボルの説明を表示 |
| `lsp-goto-definition` | シンボルの定義へ移動 |
| `lsp-completion` | カーソル位置で補完を要求・適用 |
| `lsp-find-references` | シンボルを使っている位置を一覧表示 |
| `lsp-rename-symbol NEWNAME` | 変更内容を確認してから複数ファイルのシンボル名を変更 |
| `workspace-edit-undo` | 直近の複数ファイル変更やコードアクションを取り消す |
| `lsp-status` | 現在のバッファの言語サーバー、プロジェクトルート、サーバー状態を表示 |
| `lsp-document-symbols` | 現在のバッファのシンボル一覧から移動 |
| `lsp-workspace-symbol QUERY` | Workspace 内のシンボルを検索 |
| `lsp-format` | 言語サーバーで現在のバッファを整形 |
| `lint` | 言語モードのチェッカー（PHP は `php -l`）で現在のバッファを検査 |
| `lsp-code-action-quickfix` | カーソルまたは選択範囲のコードアクションを表示・適用 |

言語サーバーによっては一部の操作に対応していません。複数ファイルへの変更は検証後に表示され、適用前に確認できます。適用後も未保存状態で、通常のバッファ Undo で取り消せます。

`F1` はホバー（画像上では画像情報）、`F2` は利用可能か確認したうえでのシンボル名変更、`F3` は LSP 補完に割り当てられています。`Alt+z` は現在のファイルのディレクトリで、`F8` は現在の Workspace のディレクトリで対話型シェルを開きます（「[Workspace のディレクトリで開くシェル](#workspace-のディレクトリで開くシェル)」を参照）。`F5` は次の Workspace、`F6` は現在の Workspace 内の次の RootTree、`F7` は現在の RootTree 内のビューに切り替えます。

言語サーバーのトリガー文字（gopls の `.` など）を入力すると、自動補完も始まります。候補はカーソル位置の上下に最大 10 行表示され、残りはスクロールできます。ミニバッファには絞り込み文字列と選択中候補の説明が表示されます。

| キー | 機能 |
|---|---|
| `Up` / `Down` / `C-p` / `C-n` | 候補選択（`PgUp` / `PgDn` / `Home` / `End` も使用可能） |
| `Enter` | 選択中の候補を適用 |
| `Tab` | 絞り込み入力と説明表示を切り替え（説明はカーソルキーでスクロール） |
| `Esc` | 説明を閉じる（`Tab` で再表示） |
| `C-g` | 補完をキャンセル |

キャンセルしても絞り込み欄に入力した文字は失われず、バッファに入力されます。識別子に使えない文字（例: `(`）を入力すると補完を終了してその文字を挿入します。候補がなくなった場合も自動補完を終了します。

## プロジェクトの状況

### 最近の変更

- バッファ一覧の範囲指定: `C-x C-b` で表示するバッファを Mark 一覧や `recent-open` と同様に PathScope（機能名 `buffers`）で選べるようにした。絞り込み欄に `|current`（既定。default workspace でも current）、`|workspaces`（default 以外の開いているすべての Workspace）、`|all`（開いているすべての Workspace）を入力して `Enter` で切り替え、`Tab` で `|` の語を補完する。開いているバッファは表示した Workspace に属し、どの Workspace にも属さないバッファはパスが範囲内なら表示する（`|all` では常に表示）。閉じたバッファは範囲内の Workspace のものを表示し、開いていない Workspace の記録は表示しない
- バッファ一覧の `|dirty`: 未保存の変更がある開いているバッファだけを表示する（閉じたバッファは表示しない）。もう一度入力すると元に戻る。一覧を開いている間は維持する
- `|current` 以外の範囲では、各行に `[workspace]` 列で所属 Workspace を表示し（同名 Workspace は `a/ge`、どこにも属さないバッファは `-`）、文字の絞り込みはこの列にも一致する。エコー行には範囲と件数（`scope: current  open 5/12  closed 3/7`）を表示する
- バッファ一覧の `Delete` / `C-d`: この Workspace またはどの Workspace にも属さない開いているバッファは `y/n` の確認後に閉じる。他の Workspace の開いているバッファは閉じずにその旨を表示する（バッファはその Workspace で閉じる）

### 今後の予定

- **コア:** 描画の最適化、機能とコードベースの最適化、バグ修正と安定性向上
- **編集:** 検索と置換、スペルチェッカー、UTF-8 正規化
- **言語・ファイル:** ファイル種別向けの言語パッケージ

### 現時点で予定していない機能

- **マクロ言語:** キーボードマクロの記録と再生はすでに利用できます。
- **プラグインシステム:** `keyset_foo.go` ファイルなどを使い、`ge` パッケージに独自機能を直接実装できます。
- **組み込みターミナル:** 追加の Leaf として実装できます。

## インストール

標準ビルドをインストールします。

```bash
go install github.com/ge-editor/ge@latest
```

Tree-sitter のシンタックスハイライト（C ランタイム）を有効にする場合:

```bash
CGO_ENABLED=1 go install -tags="cts,cgo,hunspell" github.com/ge-editor/ge@latest
```

`git` ビルドタグを付けると、最終コミットから変更された行を行番号欄に表示します（[最終コミットからの変更](#最終コミットからの変更)）。`git` を実行します。`make` では `git` が既定の `TAG` に含まれます。無効にするには `make TAG="cts cgo hunspell debug"` のように指定します。`go install` では `-tags="cts,cgo,hunspell,git"` を指定します。

`marklabel` ビルドタグを付けると、Mark 一覧にはマーク設定時に保存したラベルを表示します（バッファやファイルを読みません）。タグなしでは現在マーク位置にあるテキストを表示します。`make` では `make TAG="cts cgo debug marklabel"` を指定します。

### 最終コミットからの変更

`git` ビルドタグで有効になります。行番号の左右に空きがあり、それぞれの空きに上下 2 つのマーク（前景色と背景色を持つ上半ブロック `▀`）を表示するため、1 行につき最大 4 つのマークを置けます。`editorleaf.RegisterGutterProvider` でマークを追加できます。Provider は自身が所有するスロットだけを設定します。

最初の Provider はバッファ（保存済み・未保存を問わず）と `HEAD` のファイルを比較し、左側に表示します。

| 表示 | 意味 |
|---|---|
| 緑 | 追加された行 |
| 琥珀色 | 変更された行 |
| 赤（直上行の下半分） | 削除された行（ファイル先頭での削除は最初の行の上半分） |

カーソル位置の変更箇所で使える `ESC-x` コマンド:

| コマンド | 説明 |
|---|---|
| `git-hunk-show` | コミット時点の内容をミニバッファに表示。`w` でコピー、`r` で復元、Enter で閉じる |
| `git-hunk-copy` | コミット時点の内容を kill buffer とクリップボードにコピー |
| `git-hunk-revert` | コミット時点の内容に戻す（Undo 1 回分） |
| `git-refresh` | コミットを読み直して再比較 |

コミットや checkout などでリポジトリが変わると、コミットを読み直します。Git が追跡していないファイルにはマークが付きません。UTF-8 以外のファイルは正しく比較できません。コミットとの差分が約 1,000 行を超えるバッファでは、変更部分全体に 1 つのマークを表示します。

## 使い方

インストール後、ターミナルで `ge` を実行します。

```bash
ge <text-file>
```

ファイルを指定しない場合、パイプまたはリダイレクトされた標準入力を `*stdin*` バッファに読み込みます。ファイルパスと一緒に標準入力を明示する場合は `-` を指定します。

```bash
cat notes.txt | ge
ge < notes.txt
cat notes.txt | ge - other.txt
```

ファイル名の前に `+LINE` または `+LINE:COLUMN` を指定すると、その位置にカーソルを置いて開きます。行と列は 1 始まりで、列は文字数です。ファイル範囲外の位置は内容に合わせて補正されます。末尾に指定した位置は標準入力バッファに適用されます。

```bash
ge +12:4 main.go
cat notes.txt | ge +8
ge +20 -
```

`ge --version` はバージョンを表示して終了します（エディタは起動せず、他の引数は無視します）。1 行目はバージョンとビルド日時・コミット、2 行目はビルドした Go のバージョン、プラットフォーム、ビルドタグです。`-ldflags` なしでビルドした場合は、Go がバイナリに記録したコミットを表示します。

```bash
$ ge --version
ge v0.1.28-dev - build 2026-12-08T10:20:00+0900, commit 1a2b3c4
go1.26.0 linux/amd64, tags cts,git
```

## 設定と状態ディレクトリ

状態（マーク、カーソル位置、既定 Workspace など）とスペル辞書は、実行ファイル名に対応したディレクトリに保存されます。Linux で実行ファイル名が `ge` の場合は `~/.local/state/ge/` です。`ge2` という名前のコピーやリンクで起動すると、別の状態を使います。実行ファイル名を変更せずに名前を指定するには `--exe-name` を使います。

```bash
ge --exe-name work               # ~/.local/state/work/、実行ファイルの隣に work.log
ge --exe-name=work main.go
```

- 名前は拡張子を除いた実行ファイル名の代わりに使われ、小文字に変換されます。空文字やパス区切り文字は使えません。
- このオプションはコマンドライン上の位置にかかわらず、単独で読み取られます。`ge --exe-name work --work x.ge-workspace` も有効です。

## Workspace とレイアウト

Workspace と各 RootTree のレイアウトは Workspace ファイルに保存できます。分割状態、各ビューのファイルとカーソル位置も保存されます。拡張子は慣例として `.ge-workspace` を使います。

```bash
ge --work project.ge-workspace   # Workspace ファイルを読み込む（複数指定可能）
ge --default-work                # 既定 Workspace を復元
ge DIR                           # DIR/<name>.ge-workspace があれば確認後に読み込む
```

### Workspace ファイル

- `--work FILE` または `--work=FILE` で FILE を読み込みます。複数指定した場合、最初の Workspace を表示します。
- ge は 5 秒ごとに Workspace を確認し、変更されたファイルだけを保存します。終了時にも保存します。`--work` で読み込んだ Workspace は同じファイルに保存されます。
- 既定 Workspace は状態ディレクトリの `default.ge-workspace` に保存されます（Linux では `~/.local/state/ge/`、`marks.json` と同じ場所）。`--default-work` なしでは保存ファイルを読み込みませんが、通常起動でも最後に上書き保存されます。`--default-work` で前回の状態を復元できます。
- `--work` と `--default-work` を付けずにディレクトリ `DIR` を渡すと、`DIR/<name>.ge-workspace` が存在する場合に読み込むか `[y/n]` で確認します。`<name>` はディレクトリ名を Workspace 名として使える形にしたものです（`~/go/hyo` で `ge .` を実行した場合は `hyo.ge-workspace`、`~/go/a.a` では `a_a.ge-workspace`）。ファイルがない場合や `n` を選んだ場合、従来どおりディレクトリ名（例: `hyo.main`、`a_a.main`）の Workspace を開きますが、既定 Workspace とは別扱いです。`default.ge-workspace` は変更されません。`ge` と `ge FILE` は引き続き既定 Workspace を使います。
- 切り替えメニューで作成した Workspace は、最初はファイルを持ちません。保存先が決まるまでは状態ディレクトリの `workspaces/<ID>.ge-workspace` に保存されます（Workspace の ID で名付けるので、名前を変えても移動しません）。名前が `.ge-workspace` で終わらない場合は拡張子が追加されます（`--work` も同様）。
- Workspace を閉じると（切り替えメニューの `M-Delete`）、自動保存を待たずに保存してから閉じます。保存先が未決定の Workspace は、終了時と同じく先に保存先を尋ねます（空入力なら状態ディレクトリに保存）。保存できなかった場合は閉じません。ファイルは残るので、`workspace-open` で開き直せます。

### 終了時の保存先の選択

ファイル未選択の Workspace は、終了時に `C-x C-w` と同様に保存先を尋ねます（`File to save workspace NAME in`）。`workspace-save` も同じように尋ねます。入力欄には Workspace 名から作った保存先の提案が入っています。Enter でそこに保存し、`C-u` で消せます。

| Workspace | 提案される保存先 |
|---|---|
| `ge DIR`（未保存） | `DIR/<Workspace 名>.ge-workspace`。`a.a/` で `ge .` なら `./a_a.ge-workspace`（`ge DIR` が探すファイル） |
| 切り替えメニューで作成 | `<作業ディレクトリ>/<Workspace 名>.ge-workspace` |
| 名前を変えた既定 Workspace | `<作業ディレクトリ>/<Workspace 名>.ge-workspace` |

名前を変えた後は新しい名前を使います（`./rename.ge-workspace`）。提案は作業ディレクトリの下にあれば相対パスで、それ以外は絶対パスで表示します。空入力なら状態ディレクトリ内のファイルを使います。名前を変えた既定 Workspace では、名前を `default` に戻して `default.ge-workspace` を使い続けます。

既定 Workspace の名前は常に `default` です。`workspace-or-roottree-rename` で別の名前にすると、ファイル未選択の Workspace と同じく終了時に保存先を尋ねます。保存先を選ぶと、Workspace（ID と mark を含む）はそのファイルに移り、`default.ge-workspace` は削除されます。次の `ge` では新しい既定 Workspace になります。名前を `default` に戻した場合は尋ねません。

### 名前

- 保存済みの Workspace の名前は、ファイル名から `.ge-workspace` を除いたものです（`ge-dev.ge-workspace` は Workspace `ge-dev`）。ファイルには名前を保存しません（ファイル内の `"name"` は無視します）。ファイル名を変えると Workspace 名も変わります。`.` と名前に使えない文字は `_` に置き換えます（`my.proj.ge-workspace` は `my_proj`）。
- 保存先が未決定の Workspace は仮の名前を持ちます。`ge DIR` ではディレクトリ名、`ge` では `default`、切り替えメニューでは入力した名前です。仮の名前は状態ディレクトリ内のファイルに保存され（`"name"`）、保存先の提案に使われます（上記参照）。
- Workspace とその RootTree は `workspace-name.roottreename` の形式で表します。どちらの名前にも `.`、`/ \ : * ? " < > |`、制御文字は使えません（Workspace 名はファイル名になるため。Windows も含みます）。これらを含む名前を入力すると、もう一度尋ねます。
- 同じ名前の Workspace を複数作れるのは、両方に異なるファイルが指定されている場合です。RootTree 名は同じ Workspace 内で一意にします。
- 同じ名前の Workspace は、ファイルのあるフォルダー名を名前の前に付けて表示します。`~/a/ge.ge-workspace` と `~/b/ge.ge-workspace` は `a/ge` と `b/ge`（RootTree 付きなら `a/ge.main`）です。フォルダー名も同じ場合は、区別できるまで上の階層を足します（`w1/x/ge`、`w2/x/ge`）。同名の Workspace にはすべてフォルダー名を付けますが、既定 Workspace は `default` のままです。表示名は同名の Workspace を開いたり閉じたりすると変わり、表示だけに使ってファイルには書きません。切り替えメニュー、Mark 一覧（開いていない Workspace のマークも、マークが記録しているファイルで判定）、名前変更コマンド、メッセージで使い、長いものは先頭を省略します（`…/x/ge`）。

### Workspace コマンド

`ESC-x` から実行します。

- `workspace-save [FILE]` — 現在の Workspace を保存します。FILE があればそこへ保存し、既存ファイルは上書き前に確認します。省略時は現在のファイルへ保存します。未選択なら保存先を尋ねます。
- `workspace-open` — 以前開いた Workspace の一覧から選んで開きます（「[Workspace を開き直す](#workspace-を開き直す)」を参照）。
- `workspace-set-scope [FEATURE] [all|workspaces|current|inherit]` — 現在の Workspace の PathScope を表示・設定します（「[マーク一覧の範囲](#マーク一覧の範囲-pathscope)」を参照）。`current` は Workspace の既定値、`mark all` は機能別の設定です。`inherit` は個別設定を削除します。`ESC-x` の候補から機能や値を選ぶと入力欄に挿入されるので、Enter をもう一度押して実行します。設定は Workspace ファイルに保存されます。設定すると、その機能について今回の実行中に選んだ範囲を破棄し（既定値を設定した場合はすべて破棄）、設定がすぐに効くようにします。引数なしで実行すると、今回の実行中に選んだ範囲には `(session)` を付けて表示します。
- `workspace-or-roottree-rename [TARGET] [NEWNAME]` — Workspace（`workspace-name`）または RootTree（`workspace-name.roottreename`）の名前を変更します。NEWNAME を省略すると旧名を初期値として尋ねます。TARGET を省略すると現在の Workspace を変更します。同名の Workspace は表示名（`a/ge`、`a/ge.main`）で指定します。素の名前を指定した場合は、同名の中に現在の Workspace があればそれを対象にします。保存済みの Workspace の名前を変えると、同じディレクトリ内でファイル名も変わります（`a.ge-workspace` が `b.ge-workspace` になります）。既存のファイルは上書きせず、mark は新しいファイルに追従します。ファイル未選択の Workspace は仮の名前だけが変わり、既定 Workspace は `default.ge-workspace` のままです（「終了時の保存先の選択」を参照）。
- コマンドラインで指定したファイルは復元レイアウトの一部ではありません。最初のファイルはアクティブビューで開きます。

### Workspace を開き直す

`ESC x workspace-open` は、以前開いた Workspace ファイルを新しい順に `* 名前  ディレクトリ` の形で一覧表示します（`*` は開いている Workspace）。Workspace を読み込んだとき（`--work`、`--default-work`、`ge DIR`、`ge-remote`、この一覧）と、保存先が決まったとき（`C-x C-w`、`workspace-save`、終了時の保存先の選択）にファイルを記録します。Workspace と一緒にファイル名が変わった場合は、新しい名前で記録し直します。閉じた Workspace も記録します（状態ディレクトリに保存したものも含む）。一覧は状態（`state.json`）に最大 100 件保存します。

先頭には、保存済みかどうかにかかわらず常に既定 Workspace を表示します。名前とディレクトリで絞り込み、Enter を押します。

| 行 | Enter |
|---|---|
| 開いている Workspace | 切り替える |
| ファイルがある | 読み込む |
| ファイルが削除されている | 一覧から削除する |
| ファイルを読めない | エラーを表示する（一覧には残す） |
| 既定 Workspace で、開いておらず保存もされていない | 新しい既定 Workspace を作成する |

`Delete` で選択中の行を一覧から削除します（ファイルは削除しません）。既定 Workspace は削除できません。

### Workspace のディレクトリで開くシェル

`F8` は `Alt+z` と同じ対話型シェルを、現在の Workspace（表示中の RootTree の Workspace。フォーカスのあるビューの種類は問いません）のディレクトリで開きます。`exit` で ge に戻ります。`Ctrl+Z` はこれまでどおり ge を一時停止します（ジョブ制御）。

| Workspace | ディレクトリ |
|---|---|
| 保存先が未決定（名前を変えた既定 Workspace を含む） | 提案される保存先のディレクトリ。`a.a/` で `ge .` なら `./a.a`。切り替えメニューで作成したものと名前を変えた既定 Workspace は作業ディレクトリ |
| 保存先が決定済み | `.ge-workspace` ファイルのディレクトリ。既定 Workspace は状態ディレクトリ（`~/.local/state/ge`） |
| 上記以外（ディレクトリが存在しない場合） | `~/.local/state/ge/workspaces`（なければ作成） |

### カーソル位置

通常のファイルでは、バッファを閉じたとき（および ge の終了時）にカーソル位置と折りたたみ範囲を保存し、次に開いたときに復元します。Workspace の復元時は、そのレイアウトに含まれるファイルについて Workspace 側のカーソル位置を優先します。コマンドラインの `+LINE` または `+LINE:COLUMN` はそのファイルの開始位置を指定します。開始位置を覆う折りたたみ範囲は開かれます。

各ファイルの状態は状態ディレクトリの `views`（Linux では `~/.local/state/ge/views/`）に個別に保存されます。行のテキストのハッシュを記録するため、外部編集で行が移動しても折りたたみを復元し、削除された行の範囲は破棄します。90 日間保存されなかった状態と、1,000 件を超える場合の古い状態は削除されます。旧バージョンの `state.json` にあるカーソル位置も読み取り、保存時に新しいファイルへ移します。

## マーク

Mark はファイル内の位置などを記録し、以前の作業場所へ戻るために使います。Workspace 名、RootTree 名、Workspace ファイルから読み込んだ場合はそのパスを保持します。

マークを開くときは、まず記録した Workspace と RootTree で開きます。それができず、マークのファイルが現在の Workspace のディレクトリ内にあれば現在の Workspace で開きます。それ以外は通常の方法で開きます。編集でマーク位置が削除された場合はマークを削除し、位置がずれた場合は調整します。

`M-u`（`Alt+u`）で Mark 一覧を開きます。絞り込んで Enter を押すと現在の編集コンテキストで移動し、`Alt+Enter` なら可能な場合に元の Workspace と RootTree を復元して移動します。

### マーク一覧の範囲（PathScope）

| 範囲 | 表示するマーク |
|---|---|
| `all` | すべて（既定 Workspace での既定値） |
| `workspaces` | 開いている Workspace のマーク（既定 Workspace を除く） |
| `current` | 現在の Workspace のマーク（既定値） |

ディレクトリを指定せず `ge file.go` のように起動した Workspace では、ge の作業ディレクトリを範囲判定に使います。`recent-open`（機能名 `recent`）もファイルのディレクトリで同様に判定します。Explorer のファイル一覧（`files`）と検索（`search`）は範囲内のディレクトリを対象にします。Explorer の `all` は既定 Workspace を含むすべての開いている Workspace です（`explorerleaf/README.md` を参照）。

一覧を開いている間、エコー行に `scope: current  12/48` のように範囲内と全体の件数を表示します。範囲を変えるには、フィルター欄に `|all`、`|workspaces`、`|current`（`|a`、`|w`、`|c` も可。Tab で補完）を入力して Enter を押します。フィルター文字列は消去されます。`|` から始まる文字列で絞り込むには `\|` を入力します。

こうして選んだ範囲は、ge を終了するまでその Workspace で保持し、次に一覧を開いたときもその範囲から始まります（Workspace を閉じて開き直しても同じです）。ファイルには保存しないので、次回以降も使う範囲は `workspace-set-scope` で設定します。Explorer も同じで、`explorer-scope`、`explorer-search-scope`、検索フォームの Scope 切り替えはその pane の範囲を変え、以後その Workspace に作る pane は ge の終了までその範囲から始まります。

機能ごとの範囲は、次の順に決まります。

1. 今回の実行中に選んだ範囲
2. Workspace ファイルの機能別の設定（`settings.pathScope`、`workspace-set-scope mark all`）
3. Workspace ファイルの既定値（`workspace-set-scope current`）
4. 既定 Workspace の Mark 一覧と `recent-open` なら `all`（すべてのプロジェクトのファイルが集まるため）
5. `current`

## 拡張コマンド

`ESC-x` を押し、コマンド名を入力して Enter を押します。補完に対応するコマンドは入力中に候補を絞り込めます。

| コマンド | 機能 |
|---|---|
| `language NAME` | アクティブバッファの言語モードを設定。`language` の後 Enter で一覧表示 |
| `info` | エディター情報を F1 のミニバッファビューアーに表示 |
| `reload-file` | ディスクからファイルを読み直してバッファを置き換える |
| `disk-watch [on\|off]` | バッファのファイルについて、ディスク上の変更を検知するかを設定（引数なしで切り替え）。下記参照 |
| `shell` | 現在のファイルのディレクトリで対話型シェルを開く |
| `recent-open` | 最近開いたファイルの一覧から選択。`\|all`、`\|workspaces`、`\|current` で範囲を変更（ge の終了まで保持） |
| `workspace-open` | 以前開いた Workspace を開く（「[Workspace を開き直す](#workspace-を開き直す)」を参照） |
| `multiple-cursors` | 複数カーソルを定義（「[複数カーソル](#複数カーソル)」を参照） |
| `select-leaf` | 現在のペインに表示する Leaf の種類（例: Explorer）を選択 |
| `go-install-tools` | Go バッファで gopls、dlv、staticcheck、gotests、impl、goplay をターミナルにインストール・更新 |
| `javascript-install-tools` | JavaScript バッファで npm を使って typescript と typescript-language-server をインストール・更新 |
| `typescript-install-tools` | TypeScript・TSX バッファで `javascript-install-tools` と同じ |
| `css-install-tools` | CSS バッファ（SCSS バッファでは `scss-install-tools`）で npm を使って vscode-langservers-extracted（vscode-css-language-server）をインストール・更新 |
| `! COMMAND` | シェルコマンドを実行し、標準出力をカーソル位置に挿入 |
| `\| COMMAND` | マークとカーソル間のリージョンをシェルコマンドに渡し、標準出力で置換 |

例: `C-space` でマークを設定してカーソルを移動し、`ESC-x | sort -u` を実行します。コマンドが失敗した場合や出力がない場合、リージョンは変更されません。

### ディスク上で変更されたファイル

ge はアクティブなエディターのファイルを 2 秒ごとに確認します。他のプログラムが変更すると `Reload it? (i: stop watching) [y/n/i]` と尋ねます。

| キー | 動作 |
|---|---|
| `y` | ファイルを読み直す（未保存の変更は破棄） |
| `n` | バッファはそのまま。ファイルがもう一度変わると再度尋ねる |
| `i` | バッファを閉じるまで、このファイルの変更を検知しない。状態マークは `--`（`**`）の代わりに `~-`（変更済みは `~*`）。`ESC-x disk-watch` で検知を再開 |

保存時の確認は検知しない場合も残ります。読み込み後にディスク上で変更されていれば、上書きする前に尋ねます。ディスク上で削除されたファイルは `DD` と表示します。検知しないバッファでは、削除を知らせるための確認は出しません。


## キーバインド一覧

`C-` は Ctrl、`M-` は Alt、`S-` は Shift を表します。

### 基本

| キー | 機能 |
|---|---|
| `C-x C-f` | ファイルを開く |
| `C-x C-s` | バッファを保存 |
| `C-x s` | 書き込み可能なすべてのバッファを保存 |
| `C-x C-w` | 名前を付けて保存 |
| `C-x C-q` | バッファの読み取り専用状態を切り替える |
| `C-x C-c` | ge を終了 |
| `C-x p` | Workspace / RootTree を切り替える（同名 Workspace はフォルダー名も表示） |
| `C-g` | 現在の操作をキャンセル |
| `C-/` | Undo |
| `C-x /` | Redo モードに入る（`/` で Redo を繰り返し、`C-g` で終了） |
| `M-g` | 指定行へ移動 |
| `C-c v` | 埋め込み画像をインライン表示 / ソース表示に切り替える |
| `C-c .`、`C-c ,`、`C-c /` | カーソル位置の画像を拡大 / 縮小 / 初期倍率に戻す |
| `C-s`、`C-r` | 検索フォームを開く（次節参照） |
| `ESC-x` | 拡張コマンドを実行 |

`C-x C-f` の入力中は `Tab` で選択中の候補を補完、`Enter` で開き、`M-Enter` で入力どおりのパスを開きます（`foobar` が候補にあっても新規ファイル `foo` を開けます）。

### ビューとバッファ

| キー | 機能 |
|---|---|
| `C-x w` | ビュー操作モード |
| `C-c <left>` / `C-c <right>` | アクティブビューを狭く / 広くしてウインドウサイズモードに入る（矢印キーだけで続けて変更、他のキーでモードを終了してそのキーを通常どおり処理） |
| `C-c <down>` / `C-c <up>` | アクティブビューを低く / 高くしてウインドウサイズモードに入る |
| `C-x 2` | 上下に分割 |
| `C-x 5` | 左右に分割 |
| `C-x 8` | 分割方向を切り替える |
| `C-x 0` | アクティブビューを閉じる |
| `C-x 1` | アクティブビュー以外のエディタービューを閉じる（Explorer など他の種類のビューは残す） |
| `C-x 9` | アクティブビューの最大化を切り替える |
| `C-x o`、`F7` | ビューを順に切り替える |
| `F5` | 次の Workspace に切り替える |
| `F6` | 現在の Workspace 内の次の RootTree に切り替える |
| `C-x C-o` | ビューをラベルで切り替える（`h`、`v`、`k` も使用可。`C-g` で終了） |
| `C-x C-b` | アクティブビューのバッファを切り替える。開いているバッファの後に閉じたバッファ（ge の終了時や Workspace を閉じたときに開いていたが表示していなかったファイル）を、それぞれ最近使った順に表示。表示する範囲は `\|current`（既定。default workspace でも同じ）で現在の Workspace、`\|workspaces` で default 以外の開いているすべての Workspace、`\|all` で開いているすべての Workspace のバッファ（どの Workspace にも属さないバッファはパスが範囲内なら表示）。`\|dirty` で未保存の変更がある開いているバッファだけを表示（再度入力で元に戻る）。語を入力して `Enter` で切り替え、`Tab` で補完。`\|current` 以外では `[workspace]` 列に所属 Workspace を表示（なしは `-`）。変更済み、読み取り専用、ディスク上で削除済みのバッファには状態マークを表示（閉じたバッファは 2 文字目が空白）。`Enter` で開いているバッファに切り替え / 閉じたバッファを開き直し（ファイルがなければ一覧から削除）、`Delete` / `C-d` でこの Workspace またはどこにも属さない開いているバッファを `y/n` の確認後に閉じ（他の Workspace のバッファはその旨を表示するだけ）、閉じたバッファは一覧から削除 |
| `C-x k` | この Workspace のバッファを閉じる。他 Workspace では表示を維持 |

### Workspace / RootTree 切り替えメニュー

| キー | 機能 |
|---|---|
| `C-n`、`Down` / `C-p`、`Up` | 選択を上下に移動 |
| `Home` / `End` | 先頭 / 末尾を選択 |
| `Enter` | 選択した Workspace / RootTree に切り替える |
| `Insert` / `M-Insert` | RootTree / Workspace を作成 |
| `Delete`、`C-d` | RootTree を確認後に削除 |
| `M-Delete` | 選択行の Workspace を確認後に保存して閉じる（`workspace-open` で開き直せる） |

### ビュー操作モード

| キー | 機能 |
|---|---|
| `v` / `h` | アクティブビューを縦 / 横に分割 |
| `k` | アクティブビューを閉じる |
| `t` / `r` / `b` / `l` | 上 / 右 / 下 / 左にビューを挿入 |
| `s` | 分割方向を切り替える |
| `C-f`、`Right` / `C-b`、`Left` | 右 / 左へ拡大・縮小 |
| `C-n`、`Down` / `C-p`、`Up` | 下 / 上へ拡大・縮小 |
| `1`、`2`、…、`a`、`c`、… | ラベルでビューを選択 |
| `C-g` | モードを終了 |

### カーソル移動とテキスト編集

| キー | 機能 |
|---|---|
| `C-f`、`Right` / `C-b`、`Left` | 1 文字進む / 戻る |
| `C-n`、`Down` / `C-p`、`Up` | 次 / 前の行へ |
| `Shift-Left` / `Shift-Right` | 1 単語戻る / 進む |
| `C-a` / `C-e` | 論理行の先頭 / 末尾へ |
| `Home` / `End` | 行の先頭 / 末尾へ |
| `C-v`、`PageDown` / `M-v`、`PageUp` | 画面の半分だけ下 / 上へ |
| `ESC >` / `ESC <` | ファイルの末尾 / 先頭へ |
| `C-l` | 再描画し、カーソル行を画面中央にする |
| `C-m`、`Enter` | 改行して自動インデント |
| `C-j` | 改行 |
| `C-h`、`Backspace` / `C-d`、`Delete` | 1 文字削除（後方 / カーソル位置） |
| `Shift-Backspace`、`M-Backspace` / `Shift-Delete`、`M-Delete` | 単語削除（後方 / 前方） |
| `Tab` | タブを挿入 |
| `C-k` / `C-u` | 行を削除 / 行頭まで削除 |

### 検索と置換

`C-s`（または `C-r`）で検索フォームを開きます。前回までの検索結果は残り、新しい結果はそれに重なります。消去するにはフォームの `Initialize` を使います。フォームにはオプション行（`Options: □Replace, ▣Match Case, □Whole word, □Use Regex, Initialize`）と、`Search` 欄、（置換有効時の）`Replace` 欄があり、各欄に複数行を入力できます（`Enter` または `C-j` で改行）。入力中に結果が更新され、フォームを閉じた後も結果は残ります。フォームを再度開くと前回の入力と条件を復元して同じ検索結果を更新します。Explorer の検索フォームも同様で、オプション行には `Initialize` の代わりに `Scope: current`（現在の Workspace / すべての Workspace）があります。

| キー（フォーム内） | 機能 |
|---|---|
| `Tab` / `S-Tab` | フォーカスを `Search` → `Replace`（置換有効時）→ オプション行 → `Search` の順に移動（`S-Tab` は逆順） |
| `Left`、`Right`（`C-b`、`C-f`） | オプション行で項目を選ぶ |
| `Space` | オプション行で選んだ項目（`Replace`、`Match Case`、`Whole word`、`Use Regex`）を切り替える。`Initialize` ではすべての検索結果を消去して再検索 |
| `C-s` / `C-r` | 次 / 前の一致へ移動 |
| `M-Enter` | 置換有効時に現在の一致を置換して次へ |
| `M-a` | 置換有効時にすべて置換（Undo 1 回分）して終了 |
| `M-p` / `M-n` | この欄の履歴を前 / 次へ移動 |
| `C-g` | フォームを閉じる（結果は残る） |

履歴は状態ディレクトリの `search_history.json` に保存されます。検索文字列は一致へ移動、置換、またはフォームを閉じたときに記録されます。置換文字列は置換時に記録されます。末尾の空白や空の置換文字列もそのまま保存されます。

### マークとリージョン操作

| キー | 機能 |
|---|---|
| `C-@`、`C-Space` | カーソル位置にマークを設定（既存なら解除） |
| `C-x C-x` | カーソルとマークの位置を入れ替える |
| `M-u`、`Alt+u` | Mark 一覧を開く。Enter は現在のコンテキストで移動、`Alt+Enter` は可能なら Workspace と RootTree を復元。`Delete` / `C-d` で削除。`\|all`、`\|workspaces`、`\|current` で範囲を変更し、`Tab` で `\|` の語を補完 |
| `C-w` | カーソルとマーク間のリージョンを切り取る |
| `ESC-w`、`M-w` | リージョンをコピー |
| `C-y` | kill buffer から貼り付け |
| `C-x i` | クリップボードのテキストを挿入 |
| `C-x >` / `C-x <` | リージョンをインデント / 逆インデント |

### その他の操作

| キー | 機能 |
|---|---|
| `M-p` | Quick open。Workspace のディレクトリ内と、開いているファイルを絞り込んで開く。開いているバッファには変更済み、読み取り専用、ディスク上で削除済みの状態マークを表示。最近開いたファイルは `recent-open` を使う。`ge/main.go` のようにファイル名の前に親ディレクトリを表示し、ファイル名・部分文字列・単語の先頭で検索。`@` から始めると現在のファイルと同じ種類の開いているファイルにある定義を表示 |
| `C-x =` | カーソル下の文字情報を表示 |
| `C-x I` | 日付を挿入 |
| `C-z` | サスペンド |
| `ESC-x` | 拡張コマンドを実行 |
| `M-p` / `M-n`（`ESC-x` 入力中） | コマンド履歴を前 / 次へ移動 |
| `Delete`、`C-d`（`ESC-x` の履歴表示中） | 選択した履歴を削除 |

LSP 操作も `ESC-x` コマンドから実行できます（[Language Server Protocol](#language-server-protocol)を参照）。

### 折りたたみ

言語が認識する範囲（Go の関数・型や Markdown の Sticky Scroll 範囲など）を折りたたむと、先頭行の後ろに `...` を表示して残りの行を隠します。折りたたみはペインごとに管理されます。カーソル移動は折りたたみ範囲を越えられますが、検索・ジャンプ・編集で範囲内に入ると開きます。

| キー | コマンド | 機能 |
|---|---|---|
| `C-c @ C-c` | `fold-toggle` | カーソル位置の範囲を開閉 |
| `C-c @ C-h` | `fold-hide` | 範囲を折りたたむ |
| `C-c @ C-s` | `fold-show` | 範囲とその中の範囲を開く |
| `C-c @ C-t` | `fold-hide-all` | 最上位の範囲をすべて折りたたむ |
| `C-c @ C-a` | `fold-show-all` | すべて開く |
| `C-c @ 1` ～ `9` | `fold-level N` | レベル N まで表示し、N の範囲を折りたたむ |

### Org mode

`.org` ファイルでは、見出しレベル、TODO キーワード、優先度、タグ、タイムスタンプ、計画行、ドロワー、ブロック、リスト、表、強調、リンクを色分けします。Sticky Scroll に見出しを表示し、見出し・ドロワー・ブロックを折りたためます。`#+TODO:` のキーワードを使用します。`#+STARTUP:` の `overview`、`content`、`show2levels` などはファイルを開くときの折りたたみ状態を指定します（既定は `showeverything`）。この指定があるファイルは、前回の折りたたみ状態ではなく `#+STARTUP:` に従って開きます。カーソル位置は復元し、その位置を隠す範囲は開きます。

| キー | 機能 |
|---|---|
| 見出し上の `Tab` | サブツリーを FOLDED / CHILDREN / SUBTREE で切り替え |
| `S-Tab` | ファイル全体を OVERVIEW / CONTENTS / SHOW ALL で切り替え |
| `C-c C-n` / `C-c C-p` | 次 / 前の可視見出し |
| `C-c C-f` / `C-c C-b` | 同じレベルの次 / 前の見出し |
| `C-c C-u` | 親見出しへ移動 |
| `M-Left` / `M-Right` | 見出しのレベルを上げる / 下げる。リストでは項目の字下げを変更 |
| `M-S-Left` / `M-S-Right` | サブツリーのレベルを変更。リストでは子項目と一緒に移動 |
| `M-Up` / `M-Down` | サブツリーを兄弟の前 / 後へ移動。リストでは子項目と一緒に移動 |
| `M-RET` / `M-S-RET` | サブツリー / 項目の後に新規作成。後者は TODO またはチェックボックス付き |
| `C-c C-c` | チェックボックス切り替え、リスト採番、見出しタグ設定、表整列、`#+TBLFM:` の計算 |
| `C-c *` | 表の数式を計算 |
| 表内の `Tab` / `S-Tab` | 表を整列して次 / 前のセルへ（末尾の後は新しい行） |
| 表内の `RET` | 整列して次の行の同じセルへ（末尾では新しい行） |
| `C-c C-t` | TODO キーワードを切り替え |
| `S-Up` / `S-Down` | タイムスタンプの値または見出し優先度を変更 |
| `C-c ,` | 優先度 A～C を設定（空欄で解除） |
| `C-c C-q` | タグを設定（`a:b` または `a b`、77 列目に整列） |
| `C-c C-s` / `C-c C-d` | SCHEDULED / DEADLINE を設定。`2026-12-10`、`today`、`tomorrow`、`+3d`、`+2w`、`fri 10:00` などを指定 |
| `C-c C-x p` | エントリのプロパティを設定（空欄で削除） |
| `C-c C-o`、`M-o` | リンクをたどる。リンク外の `M-o` は URL を開く |
| `C-c C-l` | カーソル位置にリンクを挿入、またはリンクを編集 |

リンクは `[[target]]`、`[[target][description]]`、または URL で記述します。`https://`、`mailto:`、`doi:` はシステムのアプリで開きます。`file:notes.org`、`./a.txt`、`/abs/path`、`~/x.org` はファイルを開きます。`::*Heading`、`::#id`、`::42`、`::text` を続けるとファイル内の位置も指定できます。`*Heading`、`#id`（CUSTOM_ID）、`target`（`<<target>>`、`#+NAME: target`、見出し、またはテキスト）も同じファイル内の位置として解決されます。リンクをたどると、元の位置にマークが残ります。

Org のリンクは説明またはターゲットだけを表示し、カーソル行では編集できるよう記述全体を表示します。`ESC-x org-toggle-link-display` でペイン内の表示を切り替えられます。

リストは `- `、`+ `、`1. `、`1) ` の項目と `[ ]`、`[X]`、`[-]` のチェックボックスに対応し、順序付きリストは変更時に再採番します。チェックボックス項目の状態と `[n/m]`、`[n%]` は子項目を集計します。表は `| a | b |` 形式で、整列時に列幅を揃えます（CJK 文字は 2 桁として計算）。数式は `#+TBLFM:` に記述し、`C-c C-c` または `C-c *` で計算します。`$4=$2*$3` の列数式や `@>$4=vsum(@I..@II-1)` のフィールド数式、`vsum`、`vmean`、`vmin`、`vmax`、`vcount` などを使えます。

`ESC-x org-export-markdown` と `ESC-x org-export-html` は、バッファの内容を隣に `FILE.md`（GitHub Flavored Markdown）または `FILE.html` として出力します。タイトル・著者・日付、見出し、強調、リンク、リスト、表、ソースブロックなどを出力し、コメントや計画行、ドロワー、`:noexport:` タグのサブツリー、`COMMENT` で始まる見出し、別形式の `#+BEGIN_EXPORT` ブロックを除外します。Org のリンクは出力ファイルや見出しアンカーへ変換します。

`ESC-x org-agenda` は今日から 1 週間分のタイムスタンプ、SCHEDULED、DEADLINE を一覧表示し、期限が近い項目や遅延項目も今日に表示します。`ESC-x org-todo-list` は未完了 TODO を一覧表示します。文字入力で絞り込み、Enter で項目のファイルと位置を開きます。対象は Workspace の `agenda` 範囲にある Org ファイルと、場所を問わず開いている Org ファイルです。開いているファイルはバッファの内容を使います。

エクスポートでは Org の `#+OPTIONS:`（`toc`、`num`、`H`、`todo`、`tags`、`pri`、`p`、`prop`、`author`、`date`、`title`、`*`）、`#+SELECT_TAGS:`、`#+EXCLUDE_TAGS:` を利用できます。Org 以外のファイルでも `Tab` と `C-c @ ...` の折りたたみキーは使用できます。Org ファイルのインデントはスペースで、タブ幅は 8 列です。

### 複数カーソル

`ESC-x multiple-cursors` で開始します。定義中は通常どおりキー操作で実カーソルを移動できます。

| キー | 機能 |
|---|---|
| `Space` | 実カーソル位置にカーソルを設定 / 解除 |
| `Enter` | 定義を完了。文字入力、`Enter`、`C-j`、`Backspace`、`C-h`、`Delete`、`C-d`、`C-k`、`C-u`、`C-y`、`Tab` は全カーソル位置で実行し、カーソル移動キー（`C-f`、`C-b`、`C-n`、`C-p`、`C-a`、`C-e`、矢印、`Home`、`End`）は全カーソルを移動 |
| `C-g` | モードを終了して複数カーソルを破棄 |

### Explorer leaf

| キー | 機能 |
|---|---|
| `C-n`、`Down` / `C-p`、`Up` | 選択を上下に移動 |
| `C-v`、`PageDown` / `M-v`、`PageUp` | 1 ページ下 / 上へ移動 |
| `Home`、`ESC <` / `End`、`ESC >` | 先頭 / 末尾を選択 |
| `Enter` | 選択項目を開く。Files モードで `\|errors` / `\|warnings` を指定中は、ファイル行で診断行の折りたたみを切り替え、診断行でそのファイルの該当位置を開く |
| `Backspace`、`C-h` / `C-u` | 絞り込み文字を削除 / 絞り込みをクリア |
| `C-l` | 再読み込み |
| `Tab` | 次のモードへ切り替え |
| `Delete` | Files モードでファイルまたはディレクトリを削除。可能ならごみ箱へ移動し、ごみ箱が使えない場合は完全削除を再確認。Workspace のディレクトリは削除しない |
| `Insert` | Files モードでファイルを作成。選択中のディレクトリ内、または選択中のファイルの隣に作成。`sub/name` は親ディレクトリも作り、末尾 `/` はディレクトリを作成 |
| `C-w` | 選択項目の絶対パスを kill buffer にコピー（Files / Search モード） |
| `+` / `-` | Search モードで結果ツリーの選択行を展開 / 折りたたむ（折りたたみ済みの行で `-` は親へ移動）。他のモードでは絞り込み文字として入力 |
| `C-s` | Explorer の検索フォームを開く（`Tab` で Search モードに切り替えても開く） |
| `C-x k` | 他のペインが残る場合に Explorer のペインを閉じる |

Files モードでは `|modified`、`|untracked`、`|changed`、`|open`、`|dirty`、`|marked`、`|errors`、`|warnings` などを入力すると属性で絞り込めます。空白区切りの条件は AND、同じ条件内のカンマ区切りは OR です。`|` の入力中はエコー行に候補の説明を表示します。`|deleted` はディスク上にない Git 削除済みファイルを表示し、選択すると復元方法を案内します。

### キーボードマクロ

| キー | 機能 |
|---|---|
| `C-x (` | マクロ記録を開始 |
| `C-x )` | マクロ記録を停止 |
| `C-x e` | キーボードマクロモードに入る。`e` を押すたびに記録したマクロを実行し、`C-g` で終了 |

## Editorleaf のファンクションキー

| キー | 機能 |
|---|---|
| `C-x o`、`F7` | ビューを順に切り替える |
| `F5` | 次の Workspace に切り替える |
| `F6` | 現在の Workspace 内の次の RootTree に切り替える |
| `F1` | カーソル位置のシンボルの説明を表示（画像上では画像情報）。ビューアーでは `C-SPC` でローカルマークを設定・解除し、`M-w` でリージョンをコピー、`Enter` または `F1` で閉じる |
| `F2` | 言語サーバーでシンボル名を変更（提案された変更を確認して適用） |
| `F3` | 言語サーバーでカーソル位置の識別子を補完 |
| `F12` | 言語サーバーでシンボルの定義へ移動 |
| `Alt+]` | 言語モードが対応する場合、コメントや文字列中を除いて対応する括弧へ移動 |
| `Alt+;` | マークとカーソル間の行のコメントを切り替え |
| `F4` | カーソル位置の単語を選択。再度押すと大文字小文字を変換 |
| `Alt+z` | 現在のファイルのディレクトリで対話型シェルを開く |
| `F8` | 現在の Workspace のディレクトリで対話型シェルを開く |
| `Alt+F4` | マークとカーソル間を選択し、`F4` で大文字小文字を変換 |
| 選択中の `Delete`、`C-d`、`C-w` | 選択を削除して kill buffer に残す |
| `Alt+o` | カーソル位置の URL を開く。システムで開けない場合は kill buffer にコピー |

`F4`、`Alt+F4`、`Delete` / `C-d` / `C-w` は検索フォーム、`ESC-x`、その他の入力欄でも使えます。`C-g` は大文字小文字選択だけを終了し、それ以外のキーは選択を終了してミニバッファへ渡します。

## リモート操作

`ge-remote` はコマンドラインから実行中のエディターを操作します。ファイルを開く、Workspace / RootTree を切り替える、実行中のインスタンスを一覧表示する、標準入出力経由でアクティブバッファを読み書きする機能があります。オプションと例は `ge-remote --help` を参照してください。

## コンポーネント

- `editorleaf` — エディター UI とビュー管理
- `explorerleaf` — ファイル一覧とモード切り替えを持つ Explorer ペイン
- `ge` — エントリーポイントとキー定義
- `gelog` — ログ
- `gecore` — エディターのコアロジックとテキスト処理
- `keychord` — キーボード入力とキーシーケンス
- `language` — 言語とファイル種別固有のサポート
- `locale` — ローカライズ対応
- `theme` — テーマ管理
- `utils` — 共通ユーティリティ

## 開発

```bash
git clone https://github.com/ge-editor/ge
cd ge
make
```

動作確認済みバージョン:

```text
github.com/gdamore/tcell/v3 v3.5.0
```

## スクリーンショット

![Screenshot](./docs/screenshot.png)

## 謝辞

ge は [godit](https://github.com/nsf/godit) に着想を得て開発されました。

## ライセンス

このプロジェクトは MIT License で公開されています。
