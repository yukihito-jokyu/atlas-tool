package store

import "path/filepath"

// InstanceVersion は、動いている atlas の記録の、保存の形の版。
const InstanceVersion uint32 = 1

const instanceFile = "instance.gob"

// Instance は、この保存先を使って動いている atlas の、待ち受けるアドレスと、起動ごとに作る印。
type Instance struct {
	Address string
	Token   string
}

// SaveInstance は、動いている atlas の記録を置き換える。
func (s *Store) SaveInstance(instance Instance) error {
	return save(filepath.Join(s.dir, instanceFile), InstanceVersion, instance)
}

// Instance は、最後に記録した atlas を返す。記録がなければ fs.ErrNotExist を包んで返す。
// その atlas が今も動いているかは確かめない。
func (s *Store) Instance() (Instance, error) {
	var instance Instance

	err := load(filepath.Join(s.dir, instanceFile), InstanceVersion, &instance)

	return instance, err
}
