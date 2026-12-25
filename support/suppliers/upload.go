package suppliers

import (
	sc "app/internal/supplierconnectors"
	"app/internal/supplierconnectors/gor"
	"app/internal/supplierconnectors/koala"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"app/internal/supplierconnectors/camac"
)

const chunkSize = 1 << 20

// StartUpload is called inside the same transaction that queues the batch.
func StartUpload(ctx context.Context, supplier string, actor int64, op string, o Options, src io.Reader, size int64) (int64, error) {
	if size <= 0 || size > 192<<20 || op == "stock" && size > camac.MaxBytes {
		return 0, errors.New("dimensione file non valida")
	}
	id, err := StartFor(ctx, supplier, actor, op, o, true, false)
	if err != nil {
		return 0, err
	}
	buf := make([]byte, min(size, chunkSize))
	for part := 0; size > 0; part++ {
		n, e := io.ReadFull(src, buf[:min(int64(len(buf)), size)])
		if e != nil {
			return 0, errors.New("file incompleto")
		}
		if e = saveFile(ctx, id, fmt.Sprintf("chunk:%d", part), buf[:n]); e != nil {
			return 0, e
		}
		size -= int64(n)
	}
	if n, e := src.Read(buf[:1]); n != 0 || e != io.EOF {
		return 0, errors.New("dimensione file incoerente")
	}
	return id, nil
}

type uploadReader struct {
	ctx  context.Context
	id   int64
	part int64
	data []byte
}

func (u *uploadReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("posizione non valida")
	}
	n := 0
	for n < len(p) {
		part := off / chunkSize
		if u.part != part {
			b, e := File(u.ctx, u.id, fmt.Sprintf("chunk:%d", part))
			if e != nil {
				return n, e
			}
			u.part, u.data = part, b
		}
		pos := off % chunkSize
		if pos >= int64(len(u.data)) {
			return n, io.EOF
		}
		k := copy(p[n:], u.data[pos:])
		n += k
		off += int64(k)
	}
	return n, nil
}

func (r Run) input(ctx context.Context) (*io.SectionReader, error) {
	info, err := Snapshots.WhereEq("run_id", r.ID).WhereRaw("part LIKE 'chunk:%'").SelectRaw("coalesce(sum(octet_length(content)),0) AS size").First[struct{ Size int64 }](ctx)
	if err != nil {
		return nil, err
	}
	if info.Size > 0 {
		return io.NewSectionReader(&uploadReader{ctx: ctx, id: r.ID, part: -1}, 0, info.Size), nil
	}
	uploaded, err := Snapshots.WhereEq("run_id", r.ID).WhereEq("part", "upload").Exists(ctx)
	if err != nil {
		return nil, err
	}
	var data []byte
	if uploaded {
		data, err = File(ctx, r.ID, "upload")
	} else if (r.Operation == "stock" || r.Operation == "catalog") && koala.Supported(r.Supplier) {
		data, err = remoteFile(ctx, r.Supplier, sc.FileRequest{Catalog: r.Operation == "catalog", Brand: r.Options.V.Brand})
	} else if koala.Supported(r.Supplier) {
		return nil, errors.New("Caricare il file del fornitore")
	} else if r.Operation == "stock" && gor.Supported(r.Supplier) {
		data, err = GorFile(ctx, r.Supplier, "")
	} else if r.Operation == "stock" && r.Supplier == "innova" {
		data, err = InnovaFile(ctx, "stock", "")
	} else if r.Operation == "stock" {
		data, err = r.fetch(ctx, camac.Request{Operation: "stock"})
	} else {
		return nil, errors.New("listino assente")
	}
	if err != nil {
		return nil, err
	}
	return io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data))), nil
}
