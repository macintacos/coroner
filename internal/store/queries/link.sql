-- name: CreateLink :one
INSERT INTO event_link (
  id, from_event_id, to_event_id, kind, created_at, author
) VALUES (
  ?, ?, ?, ?, ?, ?
)
RETURNING *;

-- name: GetLink :one
SELECT * FROM event_link
WHERE id = ?;

-- name: GetLinkBetween :one
SELECT * FROM event_link
WHERE from_event_id = ? AND to_event_id = ? AND kind = ?;

-- name: ListEventLinks :many
SELECT * FROM event_link
WHERE from_event_id = sqlc.arg(event_id) OR to_event_id = sqlc.arg(event_id)
ORDER BY created_at, id;

-- name: ListTimelineLinks :many
SELECT * FROM event_link
WHERE from_event_id IN (SELECT event.id FROM event WHERE event.timeline_id = ?)
ORDER BY created_at, id;

-- name: ListTimelineLinkEnds :many
SELECT sqlc.embed(event_link),
  from_event.timeline_id AS from_timeline_id, from_timeline.name AS from_timeline_name,
  from_event.seq AS from_seq, from_event.text AS from_text,
  to_event.timeline_id AS to_timeline_id, to_timeline.name AS to_timeline_name,
  to_event.seq AS to_seq, to_event.text AS to_text
FROM event_link
JOIN event AS from_event ON from_event.id = event_link.from_event_id
JOIN timeline AS from_timeline ON from_timeline.id = from_event.timeline_id
JOIN event AS to_event ON to_event.id = event_link.to_event_id
JOIN timeline AS to_timeline ON to_timeline.id = to_event.timeline_id
WHERE event_link.from_event_id IN (SELECT event.id FROM event WHERE event.timeline_id = sqlc.arg(timeline_id))
  OR event_link.to_event_id IN (SELECT event.id FROM event WHERE event.timeline_id = sqlc.arg(timeline_id))
ORDER BY event_link.created_at, event_link.id;

-- name: DeleteLink :exec
DELETE FROM event_link
WHERE id = ?;
