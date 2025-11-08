package dto

import "fmt"

type ObjectRef struct {
	ObjectID string `json:"objectId"`
	Version  uint64 `json:"version"`
	Digest   string `json:"digest"`
}

func NewObjectRef(objectID string, version uint64, digest string) ObjectRef {
	return ObjectRef{
		ObjectID: objectID,
		Version:  version,
		Digest:   digest,
	}
}

func (r ObjectRef) Validate() error {
	if r.ObjectID == "" {
		return fmt.Errorf("objectId is required")
	}
	if r.Version == 0 {
		return fmt.Errorf("version must be greater than 0")
	}
	if r.Digest == "" {
		return fmt.Errorf("digest is required")
	}
	return nil
}

func (r ObjectRef) String() string {
	return fmt.Sprintf("%s@v%d(%s)", r.ObjectID, r.Version, r.Digest)
}

func (r ObjectRef) Equal(other ObjectRef) bool {
	return r.ObjectID == other.ObjectID &&
		r.Version == other.Version &&
		r.Digest == other.Digest
}
