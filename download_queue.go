package main

// The download queue (from the pristenskiiMichail fork): two downloads at a time, the
// rest wait in order; a track asked for twice is downloaded once; a playlist is saved
// with its tracks in its own order once every one of them is there.

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"
)

const parallelDownloads = 2

type downloadState string // also the i18n key of the state

const (
	downloadWaiting downloadState = "dl.waiting"
	downloadActive  downloadState = "dl.active"
	downloadSaved   downloadState = "dl.saved"
	downloadCached  downloadState = "dl.cached"
	downloadFailed  downloadState = "dl.failed"
)

type downloadJob struct {
	track     Track
	state     downloadState
	savedKey  string
	err       error
	playlists []*downloadBatch
}

type downloadBatch struct {
	name, origin string
	jobs         []*downloadJob
	remaining    int
}

type downloadQueue struct {
	history   []*downloadJob // everything asked for in this session, for the queue window
	pending   []*downloadJob
	active    []*downloadJob
	inFlight  map[string]*downloadJob // download key → its job, while it waits or runs
	resolving int                     // album / playlist rows whose tracks are being fetched
	visible   bool                    // the queue window is open
	offset    int
}

func (q *downloadQueue) working() bool {
	return len(q.active) > 0 || len(q.pending) > 0 || q.resolving > 0
}

type downloadPlaylistMsg struct {
	list *Playlist
	err  error
}

type downloadFinishedMsg struct {
	job      *downloadJob
	savedKey string
	newFile  bool
	err      error
}

// downloadSave is saveDesktopTrack; tests swap it
var downloadSave = saveDesktopTrack

func (m *model) enqueueDownloads(tracks []Track, playlist *Playlist) tea.Cmd {
	q := &m.downloads
	if q.inFlight == nil {
		q.inFlight = make(map[string]*downloadJob)
	}
	var batch *downloadBatch
	if playlist != nil {
		batch = &downloadBatch{name: playlist.Name, origin: playlist.Origin}
	}
	playable := 0
	for _, track := range tracks {
		if track.Kind != "" {
			continue
		}
		playable++
		key := downloadKey(track)
		job := q.inFlight[key]
		if job == nil {
			job = &downloadJob{track: track, state: downloadWaiting}
			q.inFlight[key] = job
			q.pending = append(q.pending, job)
			q.history = append(q.history, job)
		}
		if batch != nil {
			batch.jobs = append(batch.jobs, job)
			batch.remaining++
			job.playlists = append(job.playlists, batch)
		}
	}
	if playable == 0 {
		m.setStatus(errMsg(T("dl.select")))
	}
	return m.startQueuedDownloads()
}

func (m *model) startQueuedDownloads() tea.Cmd {
	q := &m.downloads
	var commands []tea.Cmd
	for len(q.pending) > 0 && len(q.active) < parallelDownloads {
		job := q.pending[0]
		q.pending[0], q.pending = nil, q.pending[1:]
		job.state = downloadActive
		q.active = append(q.active, job)
		track := job.track
		commands = append(commands, func() tea.Msg {
			saved, newFile, err := downloadSave(track)
			return downloadFinishedMsg{job, saved, newFile, err}
		})
	}
	if !q.working() && m.sendAfterDownload { // U pressed while downloading: now it can go
		m.sendAfterDownload = false
		m.sendDownloads()
	}
	return tea.Batch(commands...)
}

func (m *model) finishDownload(msg downloadFinishedMsg) tea.Cmd {
	q := &m.downloads
	job := msg.job
	delete(q.inFlight, downloadKey(job.track))
	q.active = slices.DeleteFunc(q.active, func(active *downloadJob) bool { return active == job })
	job.savedKey, job.err = msg.savedKey, msg.err
	switch {
	case msg.err != nil:
		job.state = downloadFailed
		m.setStatus(errMsg(T("dl.failed") + " · " + job.track.Display() + " · " + msg.err.Error()))
	case msg.newFile:
		job.state = downloadSaved
	default:
		job.state = downloadCached
	}
	if msg.err == nil {
		m.setStatus(okMsg(T(string(job.state)) + " · " + job.track.Display()))
	}
	for _, batch := range job.playlists {
		batch.remaining--
		if batch.remaining == 0 {
			if err := saveDownloadedPlaylist(batch); err != nil {
				m.setStatus(errMsg(Tf("dl.listFailed", batch.name, err.Error())))
			} else {
				m.setStatus(okMsg(Tf("dl.listSaved", batch.name)))
			}
		}
	}
	job.playlists = nil
	return m.startQueuedDownloads()
}

// saveDownloadedPlaylist keeps the playlist (its tracks in order) in the catalog
func saveDownloadedPlaylist(batch *downloadBatch) error {
	keys := make([]string, 0, len(batch.jobs))
	for _, job := range batch.jobs {
		if job.err != nil {
			return job.err
		}
		keys = append(keys, job.savedKey)
	}
	downloadsMu.Lock()
	defer downloadsMu.Unlock()
	catalog, err := readDownloads()
	if err != nil {
		return err
	}
	id := downloadID(batch.name + "\x00" + batch.origin)
	catalog.Lists[id] = savedList{ID: id, Name: batch.name, Tracks: keys}
	return writeDownloads(catalog)
}

// summary: the line in the footer while downloads run
func (q *downloadQueue) summary(width int) string {
	if len(q.active) == 0 {
		return T("dl.loadingList")
	}
	prefix := T("dl.active") + " · "
	suffix := ""
	if len(q.pending) > 0 {
		suffix = " · " + Tf("dl.waitingCount", len(q.pending))
	}
	const separator = " / "
	available := width - runewidth.StringWidth(prefix+suffix) - (len(q.active)-1)*len(separator)
	names := make([]string, 0, len(q.active))
	for i, job := range q.active {
		share := max(1, available/(len(q.active)-i))
		name := trunc(sanitize(job.track.Display()), share)
		available -= runewidth.StringWidth(name)
		names = append(names, name)
	}
	return prefix + strings.Join(names, separator) + suffix
}

func (m *model) openDownloadQueue() {
	q := &m.downloads
	q.visible = true
	q.offset = max(0, len(q.history)-(m.h-3))
	for i, job := range q.history {
		if job.state == downloadWaiting || job.state == downloadActive {
			q.offset = i
			break
		}
	}
}

// viewDownloadQueue: the whole screen, every download of this session with its state
func (m *model) viewDownloadQueue(w int) string {
	q := &m.downloads
	rows := m.h - 3
	q.offset = min(max(q.offset, 0), max(0, len(q.history)-rows))
	lines := make([]string, 0, rows)
	for _, job := range q.history[q.offset:min(len(q.history), q.offset+rows)] {
		label := pad(T(string(job.state)), 15)
		style := stDim
		switch job.state {
		case downloadActive:
			style = stA
		case downloadSaved, downloadCached:
			style = stPlay
		case downloadFailed:
			style = stB
		}
		description := sanitize(job.track.Display())
		if job.err != nil {
			description += " · " + sanitize(job.err.Error())
		}
		lines = append(lines, " "+style.Render(label)+stText.Render(trunc(description, w-20)))
	}
	if len(lines) == 0 {
		message := T("dl.emptyQueue")
		if q.resolving > 0 {
			message = T("dl.loadingList")
		}
		lines = append(lines, " "+stDim.Render(message))
	}
	close := T("dl.queueClose")
	m.addZone(1, m.h-1, runewidth.StringWidth(close)+2, 1, "downloadClose", 0, "")
	return box(T("dl.queue"), lines, w, m.h-1, true) + "\n " + stBtn.Render(close)
}
