package store

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

// Store is the database. Its methods are safe from any goroutine.
type Store struct {
	db *sqlite.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS pinboards (
	id       INTEGER PRIMARY KEY,
	name     TEXT NOT NULL,
	color    INTEGER NOT NULL,
	position INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS apps (
	bundle_id TEXT PRIMARY KEY,
	name      TEXT NOT NULL,
	color     TEXT NOT NULL,
	icon      BLOB
);
CREATE TABLE IF NOT EXISTS items (
	id       INTEGER PRIMARY KEY,
	list_id  INTEGER NOT NULL,
	kind     INTEGER NOT NULL,
	title    TEXT NOT NULL DEFAULT '',
	text     TEXT NOT NULL DEFAULT '',
	search   TEXT NOT NULL DEFAULT '',
	meta     TEXT NOT NULL DEFAULT '{}',
	preview  BLOB,
	checksum TEXT NOT NULL,
	app_id   TEXT NOT NULL DEFAULT '',
	ord      REAL NOT NULL DEFAULT 0,
	created  INTEGER NOT NULL,
	copied   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS items_list_copied ON items(list_id, copied DESC);
CREATE INDEX IF NOT EXISTS items_checksum ON items(checksum);
CREATE INDEX IF NOT EXISTS items_copied ON items(copied DESC);
CREATE TABLE IF NOT EXISTS item_data (
	item_id INTEGER PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE,
	data    BLOB NOT NULL
);
`

// Open opens or creates the database at path.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		return nil, err
	}
	for _, stmt := range []string{"PRAGMA journal_mode=WAL", "PRAGMA synchronous=NORMAL"} {
		if _, err := db.Query(ctx, stmt); err != nil {
			db.Close()
			return nil, err
		}
	}
	for _, stmt := range strings.Split(schema, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := db.Execute(ctx, stmt); err != nil {
			db.Close()
			return nil, fmt.Errorf("store: schema: %w", err)
		}
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

const itemColumns = "id, list_id, kind, title, text, meta, preview, checksum, app_id, ord, created, copied"

// lightColumns are itemColumns without the preview and with the text cut.
const lightColumns = "id, list_id, kind, title, substr(text, 1, 600), meta, NULL, checksum, app_id, ord, created, copied"

func scanItem(row []any) Item {
	it := Item{
		ID:       asInt(row[0]),
		ListID:   asInt(row[1]),
		Kind:     Kind(asInt(row[2])),
		Title:    asString(row[3]),
		Text:     asString(row[4]),
		Checksum: asString(row[7]),
		AppID:    asString(row[8]),
		Order:    asFloat(row[9]),
		Created:  time.UnixMilli(asInt(row[10])),
		Copied:   time.UnixMilli(asInt(row[11])),
	}
	_ = json.Unmarshal([]byte(asString(row[5])), &it.Meta)
	if b, ok := row[6].([]byte); ok {
		it.Preview = b
	}
	return it
}

// Query selects items to show.
type Query struct {
	ListID int64
	Text   string // matched against text, title, OCR text and app name
	Kinds  []Kind // empty is every kind
	AppIDs []string
	Limit  int // 0 is no limit
	// Light leaves out previews and cuts texts to their first 600
	// characters, which is all a card shows: Preview loads one apart.
	Light bool
}

// Items returns the items of a list: every item for History, newest first,
// a pinboard's in its order.
func (s *Store) Items(ctx context.Context, q Query) ([]Item, error) {
	where := []string{"1"}
	var args []any
	if q.ListID != History {
		where = append(where, "list_id = ?")
		args = append(args, q.ListID)
	}
	if t := strings.TrimSpace(q.Text); t != "" {
		for _, word := range strings.Fields(t) {
			like := "%" + escapeLike(word) + "%"
			where = append(where, `(search LIKE ? ESCAPE '\'
				OR app_id IN (SELECT bundle_id FROM apps WHERE name LIKE ? ESCAPE '\'))`)
			args = append(args, like, like)
		}
	}
	if len(q.Kinds) > 0 {
		where = append(where, "kind IN ("+placeholders(len(q.Kinds))+")")
		for _, k := range q.Kinds {
			args = append(args, int(k))
		}
	}
	if len(q.AppIDs) > 0 {
		where = append(where, "app_id IN ("+placeholders(len(q.AppIDs))+")")
		for _, a := range q.AppIDs {
			args = append(args, a)
		}
	}
	order := "copied DESC, id DESC" // two copies in a millisecond: the later first
	if q.ListID != History {
		order = "ord ASC, copied DESC, id DESC"
	}
	cols := itemColumns
	if q.Light {
		cols = lightColumns
	}
	sql := "SELECT " + cols + " FROM items WHERE " + strings.Join(where, " AND ") + " ORDER BY " + order
	if q.Limit > 0 {
		sql += fmt.Sprintf(" LIMIT %d", q.Limit)
	}
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(rows.Values))
	for _, r := range rows.Values {
		items = append(items, scanItem(r))
	}
	return items, nil
}

// Item returns one item.
func (s *Store) Item(ctx context.Context, id int64) (Item, bool, error) {
	rows, err := s.db.Query(ctx, "SELECT "+itemColumns+" FROM items WHERE id = ?", id)
	if err != nil || len(rows.Values) == 0 {
		return Item{}, false, err
	}
	return scanItem(rows.Values[0]), true, nil
}

// Preview returns an item's thumbnail, or nil.
func (s *Store) Preview(ctx context.Context, id int64) ([]byte, error) {
	rows, err := s.db.Query(ctx, "SELECT preview FROM items WHERE id = ?", id)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	b, _ := rows.Values[0][0].([]byte)
	return b, nil
}

// FindByChecksum returns the item holding the same content, pinned or not.
func (s *Store) FindByChecksum(ctx context.Context, checksum string) (Item, bool, error) {
	rows, err := s.db.Query(ctx, "SELECT "+itemColumns+" FROM items WHERE checksum = ? LIMIT 1", checksum)
	if err != nil || len(rows.Values) == 0 {
		return Item{}, false, err
	}
	return scanItem(rows.Values[0]), true, nil
}

// Insert adds an item with its pasteboard data and returns its ID.
func (s *Store) Insert(ctx context.Context, it Item, data Data) (int64, error) {
	meta, err := json.Marshal(it.Meta)
	if err != nil {
		return 0, err
	}
	blob, err := encodeData(data)
	if err != nil {
		return 0, err
	}
	if it.Created.IsZero() {
		it.Created = time.Now()
	}
	if it.Copied.IsZero() {
		it.Copied = it.Created
	}
	if it.ListID != History && it.Order == 0 {
		rows, err := s.db.Query(ctx, "SELECT COALESCE(MAX(ord), 0) FROM items WHERE list_id = ?", it.ListID)
		if err != nil {
			return 0, err
		}
		it.Order = asFloat(rows.Values[0][0]) + 1
	}
	res, err := s.db.Execute(ctx, `INSERT INTO items (list_id, kind, title, text, search, meta, preview, checksum, app_id, ord, created, copied)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		it.ListID, int(it.Kind), it.Title, it.Text, it.SearchText(), string(meta), nullBlob(it.Preview), it.Checksum, it.AppID, it.Order,
		it.Created.UnixMilli(), it.Copied.UnixMilli())
	if err != nil {
		return 0, err
	}
	if _, err := s.db.Execute(ctx, "INSERT INTO item_data (item_id, data) VALUES (?, ?)", res.LastInsertID, blob); err != nil {
		return 0, err
	}
	return res.LastInsertID, nil
}

// Touch marks an item copied again now, from app, which brings it to the
// front of the history.
func (s *Store) Touch(ctx context.Context, id int64, appID string, at time.Time) error {
	_, err := s.db.Execute(ctx, "UPDATE items SET copied = ?, app_id = CASE WHEN ? = '' THEN app_id ELSE ? END WHERE id = ?",
		at.UnixMilli(), appID, appID, id)
	return err
}

// SetTitle renames an item; "" restores the name its kind gives it.
func (s *Store) SetTitle(ctx context.Context, id int64, title string) error {
	it, ok, err := s.Item(ctx, id)
	if err != nil || !ok {
		return err
	}
	it.Title = strings.TrimSpace(title)
	_, err = s.db.Execute(ctx, "UPDATE items SET title = ?, search = ? WHERE id = ?", it.Title, it.SearchText(), id)
	return err
}

// SetMeta replaces an item's metadata, and its preview when preview is
// not nil, as link previews and recognized text arrive.
func (s *Store) SetMeta(ctx context.Context, id int64, m Meta, preview []byte) error {
	it, ok, err := s.Item(ctx, id)
	if err != nil || !ok {
		return err
	}
	it.Meta = m
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if preview != nil {
		_, err = s.db.Execute(ctx, "UPDATE items SET meta = ?, search = ?, preview = ? WHERE id = ?", string(b), it.SearchText(), nullBlob(preview), id)
	} else {
		_, err = s.db.Execute(ctx, "UPDATE items SET meta = ?, search = ? WHERE id = ?", string(b), it.SearchText(), id)
	}
	return err
}

// Replace changes an item's content after an edit.
func (s *Store) Replace(ctx context.Context, it Item, data Data) error {
	meta, err := json.Marshal(it.Meta)
	if err != nil {
		return err
	}
	blob, err := encodeData(data)
	if err != nil {
		return err
	}
	_, err = s.db.Transaction(ctx, []sqlite.Statement{
		{SQL: "UPDATE items SET kind = ?, text = ?, search = ?, meta = ?, preview = ?, checksum = ? WHERE id = ?",
			Args: []any{int(it.Kind), it.Text, it.SearchText(), string(meta), nullBlob(it.Preview), it.Checksum, it.ID}},
		{SQL: "INSERT OR REPLACE INTO item_data (item_id, data) VALUES (?, ?)", Args: []any{it.ID, blob}},
	})
	return err
}

// SetOrder moves a pinboard item.
func (s *Store) SetOrder(ctx context.Context, id int64, order float64) error {
	_, err := s.db.Execute(ctx, "UPDATE items SET ord = ? WHERE id = ?", order, id)
	return err
}

// Delete removes items.
func (s *Store) Delete(ctx context.Context, ids ...int64) error {
	if len(ids) == 0 {
		return nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	_, err := s.db.Execute(ctx, "DELETE FROM items WHERE id IN ("+placeholders(len(ids))+")", args...)
	return err
}

// Data returns the pasteboard content of an item.
func (s *Store) Data(ctx context.Context, id int64) (Data, error) {
	rows, err := s.db.Query(ctx, "SELECT data FROM item_data WHERE item_id = ?", id)
	if err != nil {
		return Data{}, err
	}
	if len(rows.Values) == 0 {
		return Data{}, fmt.Errorf("store: item %d has no data", id)
	}
	b, _ := rows.Values[0][0].([]byte)
	return decodeData(b)
}

// Pin moves an item into a pinboard, at its end; History unpins it.
func (s *Store) Pin(ctx context.Context, id, pinboard int64) error {
	ord := 0.0
	if pinboard != History {
		rows, err := s.db.Query(ctx, "SELECT COALESCE(MAX(ord), 0) + 1 FROM items WHERE list_id = ?", pinboard)
		if err != nil {
			return err
		}
		ord = asFloat(rows.Values[0][0])
	}
	_, err := s.db.Execute(ctx, "UPDATE items SET list_id = ?, ord = ? WHERE id = ?", pinboard, ord, id)
	return err
}

// Duplicate copies an item into the same list, as a new copy now.
func (s *Store) Duplicate(ctx context.Context, id int64) (int64, error) {
	it, ok, err := s.Item(ctx, id)
	if err != nil || !ok {
		return 0, err
	}
	data, err := s.Data(ctx, id)
	if err != nil {
		return 0, err
	}
	it.ID, it.Order = 0, 0
	it.Created, it.Copied = time.Now(), time.Now()
	it.Checksum += "+" + strconv.FormatInt(time.Now().UnixNano(), 36)
	return s.Insert(ctx, it, data)
}

// PruneHistory deletes history items last copied before cutoff.
func (s *Store) PruneHistory(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := s.db.Execute(ctx, "DELETE FROM items WHERE list_id = ? AND copied < ?", History, cutoff.UnixMilli())
	return res.Changes, err
}

// CountOlder counts history items last copied before cutoff.
func (s *Store) CountOlder(ctx context.Context, cutoff time.Time) (int64, error) {
	rows, err := s.db.Query(ctx, "SELECT COUNT(*) FROM items WHERE list_id = ? AND copied < ?", History, cutoff.UnixMilli())
	if err != nil {
		return 0, err
	}
	return asInt(rows.Values[0][0]), nil
}

// EraseHistory deletes the whole history; pinboards stay.
func (s *Store) EraseHistory(ctx context.Context) error {
	_, err := s.db.Execute(ctx, "DELETE FROM items WHERE list_id = ?", History)
	return err
}

// Pinboards returns the pinboards in their order.
func (s *Store) Pinboards(ctx context.Context) ([]Pinboard, error) {
	rows, err := s.db.Query(ctx, "SELECT id, name, color, position FROM pinboards ORDER BY position, id")
	if err != nil {
		return nil, err
	}
	out := make([]Pinboard, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, Pinboard{ID: asInt(r[0]), Name: asString(r[1]), Color: int(asInt(r[2])), Position: int(asInt(r[3]))})
	}
	return out, nil
}

// CreatePinboard adds a pinboard at the end.
func (s *Store) CreatePinboard(ctx context.Context, name string, color int) (Pinboard, error) {
	rows, err := s.db.Query(ctx, "SELECT COALESCE(MAX(position), -1) + 1 FROM pinboards")
	if err != nil {
		return Pinboard{}, err
	}
	p := Pinboard{Name: name, Color: color, Position: int(asInt(rows.Values[0][0]))}
	res, err := s.db.Execute(ctx, "INSERT INTO pinboards (name, color, position) VALUES (?, ?, ?)", p.Name, p.Color, p.Position)
	if err != nil {
		return Pinboard{}, err
	}
	p.ID = res.LastInsertID
	return p, nil
}

// UpdatePinboard renames, recolors or moves a pinboard.
func (s *Store) UpdatePinboard(ctx context.Context, p Pinboard) error {
	_, err := s.db.Execute(ctx, "UPDATE pinboards SET name = ?, color = ?, position = ? WHERE id = ?", p.Name, p.Color, p.Position, p.ID)
	return err
}

// DeletePinboard deletes a pinboard and the items pinned to it.
func (s *Store) DeletePinboard(ctx context.Context, id int64) error {
	_, err := s.db.Transaction(ctx, []sqlite.Statement{
		{SQL: "DELETE FROM items WHERE list_id = ?", Args: []any{id}},
		{SQL: "DELETE FROM pinboards WHERE id = ?", Args: []any{id}},
	})
	return err
}

// Apps returns every known source app, by bundle identifier.
func (s *Store) Apps(ctx context.Context) (map[string]App, error) {
	rows, err := s.db.Query(ctx, "SELECT bundle_id, name, color, icon FROM apps")
	if err != nil {
		return nil, err
	}
	out := make(map[string]App, len(rows.Values))
	for _, r := range rows.Values {
		a := App{BundleID: asString(r[0]), Name: asString(r[1]), Color: asString(r[2])}
		a.Icon, _ = r[3].([]byte)
		out[a.BundleID] = a
	}
	return out, nil
}

// PutApp records a source app.
func (s *Store) PutApp(ctx context.Context, a App) error {
	_, err := s.db.Execute(ctx, "INSERT OR REPLACE INTO apps (bundle_id, name, color, icon) VALUES (?, ?, ?, ?)",
		a.BundleID, a.Name, a.Color, nullBlob(a.Icon))
	return err
}

func encodeData(d Data) ([]byte, error) {
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(d); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func decodeData(b []byte) (Data, error) {
	var d Data
	err := gob.NewDecoder(bytes.NewReader(b)).Decode(&d)
	return d, err
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// nullBlob binds an empty BLOB as NULL; the driver takes nil for NULL.
func nullBlob(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

func asInt(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return 0
}

func asFloat(v any) float64 {
	switch n := v.(type) {
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return 0
}

func asString(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case []byte:
		return string(s)
	}
	return ""
}
