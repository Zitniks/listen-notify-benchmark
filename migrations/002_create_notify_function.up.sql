CREATE OR REPLACE FUNCTION notify_dictionary_update() RETURNS trigger AS $$
DECLARE
    payload JSON;
BEGIN
    payload := row_to_json(NEW);

    PERFORM pg_notify('dictionary_updates', payload::text);

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS dictionary_notify_trg ON dictionary;

CREATE TRIGGER dictionary_notify_trg
AFTER INSERT OR UPDATE OR DELETE ON dictionary
FOR EACH ROW
EXECUTE FUNCTION notify_dictionary_update();

