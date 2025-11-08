package dto

import (
	"bytes"
	"fmt"
	"io"

	"github.com/fardream/go-bcs/bcs"
)

func DecodeBCSObject(data []byte) (*BCSObject, error) {
	reader := bytes.NewReader(data)

	dataTag, err := readByte(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read data tag: %w", err)
	}

	obj := &BCSObject{
		Data: Data{Tag: dataTag},
	}
	switch dataTag {
	case 0:
		obj.Data.MoveObject, err = decodeMoveObject(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to decode move object: %w", err)
		}
	case 1:
		obj.Data.MovePackage, err = decodeMovePackage(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to decode move package: %w", err)
		}
	default:
		return nil, fmt.Errorf("unknown data tag: %d", dataTag)
	}

	obj.Owner, err = decodeOwner(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to decode owner: %w", err)
	}

	prevTx, err := readBytes(reader, 32)
	if err != nil {
		return nil, fmt.Errorf("failed to read previous transaction: %w", err)
	}
	copy(obj.PreviousTransaction[:], prevTx)

	obj.StorageRebate, err = readU64(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read storage rebate: %w", err)
	}

	return obj, nil
}

func decodeMoveObject(reader io.Reader) (*MoveObject, error) {
	obj := &MoveObject{}

	typeTag, err := decodeStructTag(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to decode type: %w", err)
	}
	obj.Type = *typeTag

	transfer, err := readByte(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read has_public_transfer: %w", err)
	}
	obj.HasPublicTransfer = transfer != 0

	obj.Version, err = readU64(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read version: %w", err)
	}

	contentsLen, err := readULEB128(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read contents length: %w", err)
	}

	obj.Contents, err = readBytes(reader, int(contentsLen))
	if err != nil {
		return nil, fmt.Errorf("failed to read contents: %w", err)
	}

	return obj, nil
}

func decodeMovePackage(reader io.Reader) (*MovePackage, error) {
	pkg := &MovePackage{}

	idBytes, err := readBytes(reader, 32)
	if err != nil {
		return nil, fmt.Errorf("failed to read package id: %w", err)
	}
	copy(pkg.ID[:], idBytes)

	pkg.Version, err = readU64(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read version: %w", err)
	}

	moduleMapLen, err := readULEB128(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read module map length: %w", err)
	}

	pkg.ModuleMap = make(map[string][]byte, moduleMapLen)
	for i := uint64(0); i < moduleMapLen; i++ {
		key, err := readString(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to read module key: %w", err)
		}

		valueLen, err := readULEB128(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to read module value length: %w", err)
		}

		value, err := readBytes(reader, int(valueLen))
		if err != nil {
			return nil, fmt.Errorf("failed to read module value: %w", err)
		}

		pkg.ModuleMap[key] = value
	}

	typeOriginLen, err := readULEB128(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read type origin length: %w", err)
	}

	pkg.TypeOriginTable = make([]TypeOrigin, typeOriginLen)
	for i := uint64(0); i < typeOriginLen; i++ {
		moduleName, err := readString(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to read type origin module name: %w", err)
		}

		structName, err := readString(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to read type origin struct name: %w", err)
		}

		packageBytes, err := readBytes(reader, 32)
		if err != nil {
			return nil, fmt.Errorf("failed to read type origin package: %w", err)
		}

		var packageID ObjectID
		copy(packageID[:], packageBytes)

		pkg.TypeOriginTable[i] = TypeOrigin{
			ModuleName: moduleName,
			StructName: structName,
			Package:    packageID,
		}
	}

	linkageLen, err := readULEB128(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read linkage table length: %w", err)
	}

	pkg.LinkageTable = make(map[ObjectID]UpgradeInfo, linkageLen)
	for i := uint64(0); i < linkageLen; i++ {
		keyBytes, err := readBytes(reader, 32)
		if err != nil {
			return nil, fmt.Errorf("failed to read linkage key: %w", err)
		}

		var key ObjectID
		copy(key[:], keyBytes)

		upgradedIDBytes, err := readBytes(reader, 32)
		if err != nil {
			return nil, fmt.Errorf("failed to read upgraded id: %w", err)
		}

		var upgradedID ObjectID
		copy(upgradedID[:], upgradedIDBytes)

		upgradedVersion, err := readU64(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to read upgraded version: %w", err)
		}

		pkg.LinkageTable[key] = UpgradeInfo{
			UpgradedID:      upgradedID,
			UpgradedVersion: upgradedVersion,
		}
	}

	return pkg, nil
}

func decodeOwner(reader io.Reader) (BCSOwner, error) {
	tag, err := readByte(reader)
	if err != nil {
		return BCSOwner{}, fmt.Errorf("failed to read owner tag: %w", err)
	}

	owner := BCSOwner{Tag: tag}

	switch tag {
	case 0:
		addr, err := readBytes(reader, 32)
		if err != nil {
			return BCSOwner{}, fmt.Errorf("failed to read address owner: %w", err)
		}
		suiAddr := SuiAddress{}
		copy(suiAddr[:], addr)
		owner.Address = &suiAddr

	case 1:
		addr, err := readBytes(reader, 32)
		if err != nil {
			return BCSOwner{}, fmt.Errorf("failed to read object owner: %w", err)
		}
		suiAddr := SuiAddress{}
		copy(suiAddr[:], addr)
		owner.Address = &suiAddr

	case 2:
		version, err := readU64(reader)
		if err != nil {
			return BCSOwner{}, fmt.Errorf("failed to read shared version: %w", err)
		}
		owner.InitialSharedVersion = &version

	case 3:

	case 4:
		startVer, err := readU64(reader)
		if err != nil {
			return BCSOwner{}, fmt.Errorf("failed to read consensus start version: %w", err)
		}
		owner.ConsensusStart = &startVer

		addr, err := readBytes(reader, 32)
		if err != nil {
			return BCSOwner{}, fmt.Errorf("failed to read consensus owner: %w", err)
		}
		suiAddr := SuiAddress{}
		copy(suiAddr[:], addr)
		owner.ConsensusOwner = &suiAddr

	default:
		return BCSOwner{}, fmt.Errorf("unknown owner tag: %d", tag)
	}

	return owner, nil
}

func decodeStructTag(reader io.Reader) (*StructTag, error) {
	tag := &StructTag{}

	addr, err := readBytes(reader, 32)
	if err != nil {
		return nil, fmt.Errorf("failed to read address: %w", err)
	}
	copy(tag.Address[:], addr)

	tag.Module, err = readString(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read module: %w", err)
	}

	tag.Name, err = readString(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read name: %w", err)
	}

	typeParamsLen, err := readULEB128(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read type params length: %w", err)
	}

	tag.TypeParams = make([]TypeTag, typeParamsLen)
	for i := uint64(0); i < typeParamsLen; i++ {
		typeTag, err := decodeTypeTag(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to decode type param %d: %w", i, err)
		}
		tag.TypeParams[i] = *typeTag
	}

	return tag, nil
}

func decodeTypeTag(reader io.Reader) (*TypeTag, error) {
	tag, err := readByte(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read type tag: %w", err)
	}

	typeTag := &TypeTag{Tag: tag}

	switch tag {
	case 0, 1, 2, 3, 4, 5, 8, 9, 10:

	case 6:
		innerType, err := decodeTypeTag(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to decode vector type: %w", err)
		}
		typeTag.VectorType = innerType

	case 7:
		structTag, err := decodeStructTag(reader)
		if err != nil {
			return nil, fmt.Errorf("failed to decode struct tag: %w", err)
		}
		typeTag.Struct = structTag

	default:
		return nil, fmt.Errorf("unknown type tag: %d", tag)
	}

	return typeTag, nil
}

func readByte(reader io.Reader) (byte, error) {
	buf := make([]byte, 1)
	_, err := io.ReadFull(reader, buf)
	return buf[0], err
}

func readBytes(reader io.Reader, n int) ([]byte, error) {
	buf := make([]byte, n)
	_, err := io.ReadFull(reader, buf)
	return buf, err
}

func readU64(reader io.Reader) (uint64, error) {
	buf := make([]byte, 8)
	_, err := io.ReadFull(reader, buf)
	if err != nil {
		return 0, err
	}
	return uint64(buf[0]) | uint64(buf[1])<<8 | uint64(buf[2])<<16 | uint64(buf[3])<<24 |
		uint64(buf[4])<<32 | uint64(buf[5])<<40 | uint64(buf[6])<<48 | uint64(buf[7])<<56, nil
}

func readULEB128(reader io.Reader) (uint64, error) {
	result, _, err := bcs.ULEB128Decode[uint64](reader)
	return result, err
}

func readString(reader io.Reader) (string, error) {
	length, err := readULEB128(reader)
	if err != nil {
		return "", err
	}
	buf, err := readBytes(reader, int(length))
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

func DecodeCheckpointSummary(data []byte) (*CheckpointSummary, error) {
	reader := bytes.NewReader(data)

	summary := &CheckpointSummary{}

	var err error
	summary.Epoch, err = readU64(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read epoch: %w", err)
	}

	summary.SequenceNumber, err = readU64(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read sequence number: %w", err)
	}

	summary.NetworkTotalTransactions, err = readU64(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read network total transactions: %w", err)
	}

	contentDigest, err := readBytes(reader, 32)
	if err != nil {
		return nil, fmt.Errorf("failed to read content digest: %w", err)
	}
	summary.ContentDigest = bytesToHex(contentDigest)

	hasPrevious, err := readByte(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read has previous: %w", err)
	}

	if hasPrevious == 1 {
		prevDigest, err := readBytes(reader, 32)
		if err != nil {
			return nil, fmt.Errorf("failed to read previous digest: %w", err)
		}
		prevDigestStr := bytesToHex(prevDigest)
		summary.PreviousDigest = &prevDigestStr
	}

	summary.TimestampMs, err = readU64(reader)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("failed to read timestamp: %w", err)
	}

	return summary, nil
}

type CheckpointSummary struct {
	Epoch                    uint64
	SequenceNumber           uint64
	NetworkTotalTransactions uint64
	ContentDigest            string
	PreviousDigest           *string
	TimestampMs              uint64
}
