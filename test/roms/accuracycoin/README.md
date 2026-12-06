# AccuracyCoin

NES の精度テストを 147 項目まとめた ROM（マッパー0）。`test/it/accuracycoin_test.go` が使う。

- 入手先: https://github.com/100thCoin/AccuracyCoin（コミット `a4807f1cd4d0ef47e86a599b9acc04e5d09ab1b7` の `AccuracyCoin.nes`）
- SHA-256: `76081aeafa8e0df857eb7cace90a826cb562282aabed3b42123d5b8bd9a9d622`
- ライセンス: MIT（著作権表示と許諾文は同じディレクトリの `LICENSE`）

## テストのしかた

メニューで START を押すと全項目を順に実行し、項目ごとの結果を RAM の `$0400`〜`$04FF` に書く（bit 0 が 1 なら合格、bit 1 が 1 なら不合格で、bit 2〜7 がエラーコード）。全項目は約 2,900 フレームで終わる。テストは入力スクリプトで START を押して 3,100 フレーム動かし、結果の表が出た（実行した項目の数 `$0037` が 147）ことを確かめてから、各項目の結果が `expected.tsv` と同じか確かめる。

`expected.tsv` の項目名と結果のアドレスは、AccuracyCoin のソース（`AccuracyCoin.asm` の `TestPages:` 以降の表と `result_*` の定数）から作った。不合格の項目も含めて今の結果を固定しているので、エミュレータを直して結果が変わったら書き直す。

```bash
go test ./test/it/ -run TestAccuracyCoin -update-accuracycoin
```

エラーコードの意味は、AccuracyCoin のソースで項目の処理（`TEST_<名前>:`）を探すと、各チェックの前のコメントに書いてある。
