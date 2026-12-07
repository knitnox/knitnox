-- The Feed is gone: its posts, its settings and the kind of model that only
-- it used (video). One-way: the posts are deleted. The store keeps a copy of
-- the database before this runs (store.go, keepBefore).
--
-- Pictures in a chat and "Read aloud" stay. They use the first picture model
-- and the first voice model under Server -> Providers; the voice is the one set
-- on the model. The daily limit for what is made stays under a plainer name.
--
-- A voice typed in the Feed's settings won over the one set on the model, so
-- it is written onto the model first: onto the voice model chosen there, or
-- onto every voice model when none was chosen.
--
-- The files of the posts (data/feedmedia) are not touched: SQL cannot delete
-- files. Nothing reads that folder any more.

UPDATE models
   SET voice_name = (SELECT voice_name FROM feed_settings WHERE voice_name != '' ORDER BY user_id LIMIT 1)
 WHERE kind = 'voice'
   AND EXISTS (SELECT 1 FROM feed_settings WHERE voice_name != '')
   AND (SELECT voice_model_id FROM feed_settings WHERE voice_name != '' ORDER BY user_id LIMIT 1) IN (0, id);

DROP TABLE feed_reads;
DROP TABLE feed_posts;
DROP TABLE feed_settings;

DELETE FROM thread_tools_off WHERE key = 'feed';

DELETE FROM models WHERE kind = 'video';

DELETE FROM settings WHERE key = 'media_daily';
UPDATE settings SET key = 'media_daily' WHERE key = 'feed_media_daily';
