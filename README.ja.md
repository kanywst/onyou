<img src="assets/logo.svg" alt="specstatus logo: a black goose pointing at you with a red glove" width="150" align="right">

# specstatus

[English](README.md) | **日本語**

AI-DLC、OpenSpec、Spec Kit で開発すると、コーディングエージェントは質問や承認のたびに止まって返事を待つ。いくつも並行していると、待たせているものを見落としやすい。`specstatus` は、自分の返事を待っている作業を一覧にする。

```text
$ specstatus ~/src
YOU    shop/checkout       AI-DLC    8/22   requirements: 2 questions to answer  3m ago
YOU    blog/add-rss        OpenSpec  6/6    every task ticked: review and archive  2h ago
AGENT  api/004-rate-limit  Spec Kit  12/20  8 tasks left                         5h ago
       ? T007 is ticked, but src/limit/store.go does not exist
       ? T013 is not ticked, but src/limit/window.go was added after the plan
4 finished (--all to list)
```

この出力は架空の例。

3 つのツールがリポジトリに残す記録を読み、ファイルと食い違う場所には `?` を付ける。記録には書き込まない。モデルもネットワークも使わない。

## インストール

v0.2.0 までの名前は onyou。

```bash
brew install --cask kanywst/tap/specstatus
```

```bash
go install github.com/kanywst/specstatus@latest
```

macOS と Linux 用のバイナリは [releases](https://github.com/kanywst/specstatus/releases) にある (SBOM と cosign 署名付き)。`git` が `PATH` に必要。

## 使い方

```bash
specstatus                # 今いるリポジトリ
specstatus ~/src          # 4 階層下までの全プロジェクト (--depth で変更)
specstatus --all          # 完了した作業と、30 日動いていない作業も出す
specstatus --json         # スクリプト用に全部出す
specstatus --exit-code    # 自分待ち、疑い、読めない記録のどれかがあれば 1 で終了
```

## 誰の番か

| | YOU (自分) | AGENT (エージェント) | DONE (完了) |
| --- | --- | --- | --- |
| AI-DLC | 承認待ち、今のステージに未回答の質問がある、または作業が park されている | ステージが進行中 | ワークフローが完了 |
| OpenSpec | タスクがまだない、または全部チェック済みで archive 前 | タスクが残っている | archive 済みなので出ない |
| Spec Kit | 確認が必要な点がある、または plan か tasks がまだない | タスクが残っている | 全部チェック済み |
| Spec Kit のバグ修正 | 次の報告 (`fix` か `test`) がまだない、または `verified` になっていない | - | 修正が `verified`、またはバグではなかった |

plan のない spec が 1 つのプロジェクトに 4 つ以上あるときは、件数だけを 1 行で出す。返事待ちというより、まだ始めていない作業だから。`--all` で全部出る。

`AGENT` は「自分待ちではない」という意味で、エージェントが今動いているとは限らない。最後の列の時刻を見る。

## ? の意味

記録とリポジトリが食い違う場所に `?` を付ける。

- チェック済みのタスクに書かれたファイルがなく、git の履歴にも一度も出てこない。
- 未チェックのタスクに書かれたファイルが、計画の後に追加されて 1 時間以上たっている。
- AI-DLC のステージ一覧と監査ログが合わない。
- Spec Kit のバグ修正が `verified` なのに、テストの報告では再現手順を飛ばしたか、実行していないか、失敗している。

`?` が間違っていることもある。タスクがファイル名に触れているだけのことも、ビルドで生成されるファイルのこともある。`?` がなくても、正しくできたとは言えない。ビルドもテストもしていない。

## ライセンス

[Apache-2.0](LICENSE)
