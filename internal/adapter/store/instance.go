package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// InstanceVersion は、動いている atlas の記録の、保存の形の版。
const InstanceVersion uint32 = 2

const instanceFile = "instance.gob"

var errOtherFolder = errors.New("instance record is for another folder")

// Instance は、この保存先を使って動いている atlas の、待ち受けるアドレスと、起動ごとに作る印。
type Instance struct {
	Address string
	Token   string
}

// 動いている atlas のまま保存先を複製すると、記録も複製されるので、書いたフォルダも残す。
type instanceRecord struct {
	Dir     string
	Address string
	Token   string
}

// SaveInstance は、動いている atlas の記録を置き換える。
func (s *Store) SaveInstance(instance Instance) error {
	record := instanceRecord{s.dir, instance.Address, instance.Token}

	return save(filepath.Join(s.dir, instanceFile), InstanceVersion, record)
}

// Instance は、このフォルダで最後に記録した atlas を返す。記録がなければ fs.ErrNotExist を包んで返す。
// 別のフォルダで書いた記録はエラーにする。その atlas が今も動いているかは確かめない。
func (s *Store) Instance() (Instance, error) {
	var record instanceRecord

	if err := load(filepath.Join(s.dir, instanceFile), InstanceVersion, &record); err != nil {
		return Instance{}, err
	}

	// 大文字と小文字を区別しないファイルシステムでは、同じフォルダでもつづりが違うことがあるので、文字列では比べない
	recorded, err := os.Stat(record.Dir)
	if err != nil {
		return Instance{}, fmt.Errorf("find recorded folder: %w", err)
	}

	own, err := os.Stat(s.dir)
	if err != nil {
		return Instance{}, fmt.Errorf("find store folder: %w", err)
	}

	if !os.SameFile(recorded, own) {
		return Instance{}, errOtherFolder
	}

	return Instance{record.Address, record.Token}, nil
}
