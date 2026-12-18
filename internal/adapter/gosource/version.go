package gosource

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
)

// Version は、今動いている解析のプログラムを見分ける値を返す。わからなければ、空を返す。
// 版の番号は、上げ忘れても、開発中にビルドし直しても変わらないので、プログラムのファイルのハッシュにする。
func Version() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}

	return versionOf(path)
}

func versionOf(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}

	return hex.EncodeToString(h.Sum(nil))
}
