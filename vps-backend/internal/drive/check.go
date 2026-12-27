package drive

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
)

// Check membuktikan alur unggah pada Drive asli. plain tidak boleh membawa token:
// itulah klien yang nanti dipakai STB.
func Check(ctx context.Context, c *Client, plain *http.Client, out io.Writer) (err error) {
	step := func(format string, a ...any) { fmt.Fprintf(out, "ok: "+format+"\n", a...) }
	defer func() {
		if err != nil {
			fmt.Fprintf(out, "GAGAL: %v\n", err)
		} else {
			fmt.Fprintln(out, "LULUS")
		}
	}()

	data := make([]byte, 1<<20)
	rand.Read(data)
	sum := md5.Sum(data)

	folder, err := c.EnsureFolder(ctx, "CCTV-CHECK", "")
	if err != nil {
		return err
	}
	step("folder CCTV-CHECK")
	id, err := c.NewID(ctx)
	if err != nil {
		return err
	}
	uploadURL, err := c.StartUpload(ctx, UploadSpec{ID: id, Name: "check.mp4", ParentID: folder, Size: int64(len(data))})
	if err != nil {
		return err
	}
	step("sesi unggah dengan ID yang ditentukan di awal")
	defer func() {
		if delErr := c.Delete(context.WithoutCancel(ctx), id); err == nil {
			err = delErr
		}
	}()

	req, err := http.NewRequestWithContext(ctx, "PUT", uploadURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	res, err := plain.Do(req)
	if err != nil {
		return err
	}
	drain(res)
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return fmt.Errorf("unggah tanpa token ditolak (%d)", res.StatusCode)
	}
	step("unggah 1 MB tanpa token")

	info, err := c.Stat(ctx, id)
	if err != nil {
		return err
	}
	if info.Size != int64(len(data)) || info.MD5 != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("ukuran atau md5 berbeda: %+v", info)
	}
	step("ukuran dan md5 cocok")

	part, err := c.Open(ctx, id, "bytes=0-99")
	if err != nil {
		return err
	}
	defer part.Body.Close()
	got, err := io.ReadAll(part.Body)
	if err != nil {
		return err
	}
	if part.StatusCode != http.StatusPartialContent || !bytes.Equal(got, data[:100]) {
		return fmt.Errorf("baca sebagian gagal (%d, %d byte)", part.StatusCode, len(got))
	}
	step("baca sebagian (seek)")
	return nil
}
