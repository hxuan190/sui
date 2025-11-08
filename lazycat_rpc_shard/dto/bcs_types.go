package dto

type ObjectID [32]byte
type SuiAddress [32]byte
type TransactionDigest [32]byte

type BCSObject struct {
	Data                Data
	Owner               BCSOwner
	PreviousTransaction TransactionDigest
	StorageRebate       uint64
}

type Data struct {
	Tag         uint8
	MoveObject  *MoveObject
	MovePackage *MovePackage
}

type MoveObject struct {
	Type              StructTag
	HasPublicTransfer bool
	Version           uint64
	Contents          []byte
}

type MovePackage struct {
	ID              ObjectID
	Version         uint64
	ModuleMap       map[string][]byte
	TypeOriginTable []TypeOrigin
	LinkageTable    map[ObjectID]UpgradeInfo
}

type TypeOrigin struct {
	ModuleName string
	StructName string
	Package    ObjectID
}

type UpgradeInfo struct {
	UpgradedID      ObjectID
	UpgradedVersion uint64
}

type BCSOwner struct {
	Tag                  uint8
	Address              *SuiAddress
	InitialSharedVersion *uint64
	ConsensusStart       *uint64
	ConsensusOwner       *SuiAddress
}

type TypeTag struct {
	Tag        uint8
	VectorType *TypeTag
	Struct     *StructTag
}

type StructTag struct {
	Address    SuiAddress
	Module     string
	Name       string
	TypeParams []TypeTag
}

func (id ObjectID) String() string {
	return "0x" + bytesToHex(id[:])
}

func (addr SuiAddress) String() string {
	return "0x" + bytesToHex(addr[:])
}

func (digest TransactionDigest) String() string {
	return bytesToHex(digest[:])
}

func (m *MoveObject) ID() ObjectID {
	if len(m.Contents) < 32 {
		return ObjectID{}
	}
	var id ObjectID
	copy(id[:], m.Contents[0:32])
	return id
}

func (m *MoveObject) HexPrefix() string {
	id := m.ID()
	if id[0] == 0 {
		return "00"
	}
	return bytesToHex(id[0:1])
}

func (s *StructTag) FullName() string {
	addr := s.Address.String()
	if len(s.TypeParams) == 0 {
		return addr + "::" + s.Module + "::" + s.Name
	}

	params := ""
	for i, p := range s.TypeParams {
		if i > 0 {
			params += ", "
		}
		params += p.String()
	}

	return addr + "::" + s.Module + "::" + s.Name + "<" + params + ">"
}

func (s *StructTag) IsCoin() bool {
	return s.Address == SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2} &&
		s.Module == "coin" &&
		s.Name == "Coin"
}

func (t *TypeTag) String() string {
	switch t.Tag {
	case 0:
		return "bool"
	case 1:
		return "u8"
	case 2:
		return "u64"
	case 3:
		return "u128"
	case 4:
		return "address"
	case 5:
		return "signer"
	case 6:
		if t.VectorType != nil {
			return "vector<" + t.VectorType.String() + ">"
		}
		return "vector"
	case 7:
		if t.Struct != nil {
			return t.Struct.FullName()
		}
		return "struct"
	case 8:
		return "u16"
	case 9:
		return "u32"
	case 10:
		return "u256"
	default:
		return "unknown"
	}
}

func (o *BCSOwner) Type() uint8 {
	return o.Tag
}

func (o *BCSOwner) IsAddressOwner() bool {
	return o.Tag == 0
}

func (o *BCSOwner) IsObjectOwner() bool {
	return o.Tag == 1
}

func (o *BCSOwner) IsShared() bool {
	return o.Tag == 2
}

func (o *BCSOwner) IsImmutable() bool {
	return o.Tag == 3
}

func (o *BCSOwner) IsConsensusAddressOwner() bool {
	return o.Tag == 4
}

func bytesToHex(b []byte) string {
	const hexChars = "0123456789abcdef"
	result := make([]byte, len(b)*2)
	for i, v := range b {
		result[i*2] = hexChars[v>>4]
		result[i*2+1] = hexChars[v&0x0f]
	}
	return string(result)
}
