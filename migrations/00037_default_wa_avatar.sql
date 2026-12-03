-- +goose Up
UPDATE agents SET avatar_url = ''
WHERE avatar_url IN ('/avatars/lion.svg', '/avatars/tiger.svg', '/avatars/fox.svg', '/avatars/cat.svg', '/avatars/panda.svg')
  AND lower(username) IN ('admin', 'superadmin', 'budi', 'rina', 'bowo');

-- +goose Down
SELECT 1;
