package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	maxSegmentSize = 5 << 30
	maxSegmentMS   = 3_600_000
)

var hex32 = regexp.MustCompile(`^[0-9a-f]{32}$`)

type workspaceKey struct{}

func edgeWorkspace(r *http.Request) store.Workspace {
	return r.Context().Value(workspaceKey{}).(store.Workspace)
}

// requireEdge memeriksa kunci STB. Kunci hanya membuka gedungnya sendiri.
func (s *Server) requireEdge(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := s.Store.WorkspaceByEdgeKey(r.Context(), auth.HashToken(bearer(r)))
		if errors.Is(err, store.ErrNotFound) {
			fail(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		if err != nil {
			failErr(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), workspaceKey{}, ws)))
	}
}

func (s *Server) edgeConfig(w http.ResponseWriter, r *http.Request) {
	ws := edgeWorkspace(r)
	cams, err := s.Store.CamerasByWorkspace(r.Context(), ws.ID)
	if err != nil {
		failErr(w, r, err)
		return
	}
	type camera struct {
		ID         int64  `json:"id"`
		Code       string `json:"code"`
		Name       string `json:"name"`
		RTSPURL    string `json:"rtsp_url"`
		RTSPSubURL string `json:"rtsp_sub_url,omitempty"`
	}
	out := []camera{}
	for _, c := range cams {
		if c.IsActive {
			out = append(out, camera{c.ID, c.Code, c.Name, c.RTSPURL, c.RTSPSubURL})
		}
	}
	reply := map[string]any{"workspace": ws.Slug, "cameras": out}
	switch {
	case s.Cfg.LiveTunnel:
		tunnel := map[string]string{"user": "stb", "password": s.publishToken(ws.ID), "path": ws.Slug}
		if s.Cfg.LiveTunnelAddr != "" {
			tunnel["address"], tunnel["cert_sha256"] = s.Cfg.LiveTunnelAddr, s.Cfg.LiveTunnelPin
		}
		reply["live_tunnel"] = tunnel
	case s.Cfg.LivePublishURL != "":
		reply["live_url"] = s.Cfg.LivePublishURL + "/" + ws.Slug
	}
	writeJSON(w, http.StatusOK, reply)
}

type uploadRequest struct {
	SegmentUID string    `json:"segment_uid"`
	CameraID   int64     `json:"camera_id"`
	StartedAt  time.Time `json:"started_at"`
	DurationMS int64     `json:"duration_ms"`
	Size       int64     `json:"size"`
	MD5        string    `json:"md5"`

	TimeUncertain bool `json:"time_uncertain"`
}

func (u uploadRequest) valid() bool {
	return hex32.MatchString(u.SegmentUID) && hex32.MatchString(u.MD5) &&
		u.Size > 0 && u.Size <= maxSegmentSize && u.DurationMS > 0 && u.DurationMS <= maxSegmentMS &&
		u.StartedAt.Year() >= 1970 && u.StartedAt.Year() < 2100
}

// edgeUpload membuka alamat unggah untuk satu segmen. Aman diulang kapan pun.
func (s *Server) edgeUpload(w http.ResponseWriter, r *http.Request) {
	var in uploadRequest
	if !readJSON(w, r, &in) {
		return
	}
	if !in.valid() {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	ctx, ws := r.Context(), edgeWorkspace(r)
	cam, err := s.Store.CameraByID(ctx, in.CameraID)
	if err == nil && cam.WorkspaceID != ws.ID {
		err = store.ErrNotFound
	}
	if err != nil {
		failErr(w, r, err)
		return
	}
	rec, err := s.Store.InsertRecording(ctx, store.Recording{SegmentUID: in.SegmentUID, CameraID: cam.ID,
		StartedAt: in.StartedAt, DurationMS: in.DurationMS, FileSize: in.Size, MD5: in.MD5,
		TimeUncertain: in.TimeUncertain})
	if err != nil {
		failErr(w, r, err)
		return
	}
	if rec.CameraID != cam.ID {
		fail(w, http.StatusConflict, "uid_conflict")
		return
	}
	if rec.Status == store.StatusReady {
		writeJSON(w, http.StatusOK, uploadResponse{RecordingID: rec.ID, Status: store.StatusReady})
		return
	}
	// Segmen bisa dirapikan ulang setelah STB mati mendadak, atau waktunya dikoreksi setelah
	// jam tersinkron; isi terbaru yang berlaku.
	started := in.StartedAt.UTC().Truncate(time.Millisecond)
	if rec.FileSize != in.Size || rec.MD5 != in.MD5 || rec.DurationMS != in.DurationMS ||
		!rec.StartedAt.Equal(started) || rec.TimeUncertain != in.TimeUncertain {
		rec.FileSize, rec.MD5, rec.DurationMS = in.Size, in.MD5, in.DurationMS
		rec.StartedAt, rec.TimeUncertain = started, in.TimeUncertain
		if err := s.Store.UpdateRecordingFacts(ctx, rec); err != nil {
			failErr(w, r, err)
			return
		}
	}

	if rec.GDriveFileID != "" {
		state, err := s.checkUploaded(ctx, rec)
		if err != nil {
			s.failDrive(w, r, err)
			return
		}
		switch state {
		case uploadedOK:
			writeJSON(w, http.StatusOK, uploadResponse{RecordingID: rec.ID, Status: store.StatusReady})
			return
		case uploadedWrong:
			rec.GDriveFileID = ""
		}
	}
	if rec.GDriveFileID == "" {
		if rec.GDriveFileID, err = s.Drive.NewID(ctx); err != nil {
			s.failDrive(w, r, driveError{err})
			return
		}
		if err := s.Store.SetRecordingFile(ctx, rec.ID, rec.GDriveFileID); err != nil {
			failErr(w, r, err)
			return
		}
	}
	url, err := s.openUpload(ctx, ws, cam, rec)
	if err != nil {
		s.failDrive(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, uploadResponse{RecordingID: rec.ID, Status: store.StatusUploading, UploadURL: url})
}

type uploadResponse struct {
	RecordingID int64  `json:"recording_id"`
	Status      string `json:"status"`
	UploadURL   string `json:"upload_url,omitempty"`
}

// edgeComplete memastikan isi di Drive cocok sebelum STB boleh menghapus salinannya.
func (s *Server) edgeComplete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rec, err := s.recordingInWorkspace(ctx, r.PathValue("id"), edgeWorkspace(r).ID)
	if err != nil {
		failErr(w, r, err)
		return
	}
	state := uploadedOK
	if rec.Status != store.StatusReady {
		if state, err = s.checkUploaded(ctx, rec); err != nil {
			s.failDrive(w, r, err)
			return
		}
	}
	switch state {
	case uploadedOK:
		writeJSON(w, http.StatusOK, map[string]string{"status": store.StatusReady})
	case uploadedWrong:
		fail(w, http.StatusConflict, "mismatch")
	default:
		fail(w, http.StatusConflict, "not_uploaded")
	}
}

func (s *Server) recordingInWorkspace(ctx context.Context, rawID string, workspaceID int64) (store.Recording, error) {
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		return store.Recording{}, store.ErrNotFound
	}
	rec, err := s.Store.RecordingByID(ctx, id)
	if err != nil {
		return rec, err
	}
	cam, err := s.Store.CameraByID(ctx, rec.CameraID)
	if err == nil && cam.WorkspaceID != workspaceID {
		err = store.ErrNotFound
	}
	return rec, err
}

type uploadState int

const (
	uploadMissing uploadState = iota
	uploadedOK
	uploadedWrong
)

// checkUploaded membandingkan file di Drive dengan catatan. File yang salah dihapus dan ID-nya dilepas.
func (s *Server) checkUploaded(ctx context.Context, rec store.Recording) (uploadState, error) {
	if rec.GDriveFileID == "" {
		return uploadMissing, nil
	}
	info, err := s.Drive.Stat(ctx, rec.GDriveFileID)
	if errors.Is(err, drive.ErrNotFound) {
		return uploadMissing, nil
	}
	if err != nil {
		return 0, driveError{err}
	}
	if !info.Trashed && info.Size == rec.FileSize && info.MD5 == rec.MD5 {
		return uploadedOK, s.Store.MarkReady(ctx, rec.ID)
	}
	if info.Trashed { // folder tujuannya mungkin dibuang orang: jangan pakai lagi ID yang tersimpan
		s.Drive.ForgetFolders()
	}
	if err := s.Drive.Delete(ctx, rec.GDriveFileID); err != nil {
		return 0, driveError{err}
	}
	return uploadedWrong, s.Store.SetRecordingFile(ctx, rec.ID, "")
}

func (s *Server) openUpload(ctx context.Context, ws store.Workspace, cam store.Camera, rec store.Recording) (string, error) {
	loc, err := time.LoadLocation(ws.Timezone)
	if err != nil {
		return "", err
	}
	local := rec.StartedAt.In(loc)
	spec := drive.UploadSpec{ID: rec.GDriveFileID, Size: rec.FileSize,
		Name: fmt.Sprintf("%s_%s_%s.mp4", cam.Code, local.Format("20060102-150405"), rec.SegmentUID[:8])}
	open := func() (string, error) {
		spec.ParentID = ""
		for _, name := range []string{s.Cfg.DriveRootName, ws.Slug, cam.Code, local.Format("2006-01-02")} {
			if spec.ParentID, err = s.Drive.EnsureFolder(ctx, name, spec.ParentID); err != nil {
				return "", err
			}
		}
		return s.Drive.StartUpload(ctx, spec)
	}
	url, err := open()
	if errors.Is(err, drive.ErrNotFound) { // folder dihapus orang di Drive: buat lagi
		s.Drive.ForgetFolders()
		url, err = open()
	}
	if err != nil {
		return "", driveError{err}
	}
	return url, nil
}

type driveError struct{ err error }

func (e driveError) Error() string { return e.err.Error() }
func (e driveError) Unwrap() error { return e.err }

// failDrive membedakan gangguan Drive (502) dari kesalahan server sendiri.
func (s *Server) failDrive(w http.ResponseWriter, r *http.Request, err error) {
	var de driveError
	if errors.As(err, &de) {
		slog.Error("Drive gagal", "path", r.URL.Path, "err", err)
		fail(w, http.StatusBadGateway, "drive_unavailable")
		return
	}
	failErr(w, r, err)
}
