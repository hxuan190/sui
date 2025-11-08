package main

import (
	"bytes"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hxuan190/guppy_rpc/dto"
	"github.com/hxuan190/guppy_rpc/nats"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// ### Quick Test
// ```bash
// ./bin/mock_publisher -count 100 -rate 20
// ```

// ### Load Test
// ```bash
// ./bin/mock_publisher -continuous -rate 100
// ```

// ### Test All Prefixes
// ```bash
// ./bin/mock_publisher -random=false -count 256 -rate 50
// ```

var (
	natsURL      = flag.String("nats", "nats://localhost:4222", "NATS server URL")
	objectCount  = flag.Int("count", 100, "Number of objects to publish")
	ratePerSec   = flag.Int("rate", 10, "Objects per second")
	continuous   = flag.Bool("continuous", false, "Publish continuously")
	randomPrefix = flag.Bool("random", true, "Use random hex prefixes")
)

func main() {
	flag.Parse()

	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	zerolog.SetGlobalLevel(zerolog.InfoLevel)

	log.Info().
		Str("nats_url", *natsURL).
		Int("count", *objectCount).
		Int("rate", *ratePerSec).
		Bool("continuous", *continuous).
		Msg("Mock Publisher starting")

	client, err := nats.NewClient(&nats.ClientOptions{
		URL: *natsURL,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to connect to NATS")
	}
	defer client.Close()

	log.Info().Msg("Connected to NATS")

	streamCfg := &nats.StreamConfig{
		Name:     "SUI_OBJECTS",
		Subjects: []string{"sui.objects.*"},
	}

	_, err = client.CreateStream(streamCfg)
	if err != nil {
		log.Warn().Err(err).Msg("Stream already exists or failed to create")
	} else {
		log.Info().Msg("Created SUI_OBJECTS stream")
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	ticker := time.NewTicker(time.Second / time.Duration(*ratePerSec))
	defer ticker.Stop()

	published := 0
	errors := 0

	for {
		select {
		case <-sigChan:
			log.Info().
				Int("published", published).
				Int("errors", errors).
				Msg("Shutdown signal received")
			return

		case <-ticker.C:
			if !*continuous && published >= *objectCount {
				log.Info().
					Int("published", published).
					Int("errors", errors).
					Msg("Completed publishing")
				return
			}

			obj := generateMockObject(published)
			prefix := obj.Data.MoveObject.HexPrefix()
			subject := fmt.Sprintf("sui.objects.%s", prefix)

			data := encodeBCSObject(obj)

			if err := client.Publish(subject, data); err != nil {
				log.Error().Err(err).Str("subject", subject).Msg("Failed to publish")
				errors++
			} else {
				published++
				if published%100 == 0 {
					log.Info().
						Int("published", published).
						Str("prefix", prefix).
						Msg("Publishing progress")
				}
			}
		}
	}
}

func generateMockObject(index int) *dto.BCSObject {
	objectID := dto.ObjectID{}

	if *randomPrefix {
		objectID[0] = byte(rand.Intn(256))
	} else {
		objectID[0] = byte(index % 256)
	}

	for i := 1; i < 32; i++ {
		objectID[i] = byte(rand.Intn(256))
	}

	contents := make([]byte, 40)
	copy(contents[0:32], objectID[:])
	rand.Read(contents[32:])

	ownerAddr := dto.SuiAddress{}
	rand.Read(ownerAddr[:])

	coinType := dto.StructTag{
		Address:    dto.SuiAddress{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
		Module:     "coin",
		Name:       "Coin",
		TypeParams: []dto.TypeTag{},
	}

	return &dto.BCSObject{
		Data: dto.Data{
			Tag: 0,
			MoveObject: &dto.MoveObject{
				Type:              coinType,
				HasPublicTransfer: true,
				Version:           uint64(index + 1),
				Contents:          contents,
			},
		},
		Owner: dto.BCSOwner{
			Tag:     0,
			Address: &ownerAddr,
		},
		PreviousTransaction: dto.TransactionDigest{},
		StorageRebate:       1000,
	}
}

func encodeBCSObject(obj *dto.BCSObject) []byte {
	var buf bytes.Buffer

	buf.WriteByte(obj.Data.Tag)

	if obj.Data.MoveObject != nil {
		moveObj := obj.Data.MoveObject

		buf.Write(moveObj.Type.Address[:])
		writeString(&buf, moveObj.Type.Module)
		writeString(&buf, moveObj.Type.Name)
		writeULEB128(&buf, uint64(len(moveObj.Type.TypeParams)))
		for _, param := range moveObj.Type.TypeParams {
			buf.WriteByte(param.Tag)
		}

		if moveObj.HasPublicTransfer {
			buf.WriteByte(1)
		} else {
			buf.WriteByte(0)
		}

		writeU64(&buf, moveObj.Version)
		writeULEB128(&buf, uint64(len(moveObj.Contents)))
		buf.Write(moveObj.Contents)
	}

	buf.WriteByte(obj.Owner.Tag)
	if obj.Owner.Address != nil {
		buf.Write(obj.Owner.Address[:])
	}

	buf.Write(obj.PreviousTransaction[:])
	writeU64(&buf, obj.StorageRebate)

	return buf.Bytes()
}

func writeU64(buf *bytes.Buffer, v uint64) {
	buf.WriteByte(byte(v))
	buf.WriteByte(byte(v >> 8))
	buf.WriteByte(byte(v >> 16))
	buf.WriteByte(byte(v >> 24))
	buf.WriteByte(byte(v >> 32))
	buf.WriteByte(byte(v >> 40))
	buf.WriteByte(byte(v >> 48))
	buf.WriteByte(byte(v >> 56))
}

func writeULEB128(buf *bytes.Buffer, v uint64) {
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		buf.WriteByte(b)
		if v == 0 {
			break
		}
	}
}

func writeString(buf *bytes.Buffer, s string) {
	writeULEB128(buf, uint64(len(s)))
	buf.WriteString(s)
}
