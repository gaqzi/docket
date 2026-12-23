module Outbox exposing (Attachment, Queue, ReadResult(..), Record(..), Reply(..), Stored, counting, decoder, discard, discardRestored, empty, encode, encodeStored, entries, file, listed, putBack, read, reply, restored, storedDecoder, tick)

{-| The reports filed and not yet confirmed: sent one at a time, oldest first,
each until docket files it or refuses it. The queue holds each report's id, text
and file names; its files and page snapshot live in the page's storage, so every
change returns the storage operations the page must make, in order. A queue
restored from a report is paused and returns none. Every function here is pure.
-}

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Sync


{-| A file to go with a report: value is the browser's File object.
-}
type alias Attachment =
    { name : String
    , value : Encode.Value
    }


{-| A report as the storage lists it.
-}
type alias Stored =
    { id : String
    , text : String
    , files : List String
    }


{-| What a read of one report finds in storage; Unread when storage could not
be read. page is the whole page snapshot; refPage, when held, is the same page
with its cards named by reference.
-}
type Record
    = Found { page : String, refPage : Maybe String, files : List Attachment }
    | Gone
    | Unread


{-| Docket's answer to one attempt at filing: Filed holds the report's new id,
Refused why no attempt will do, Conflicted why docket cannot rebuild the page
as sent, and Failed may pass.
-}
type Reply
    = Filed String
    | Refused String
    | Conflicted String
    | Failed


{-| What a read is for: Upload sends the report, PutBack returns it to the box.
-}
type ReadResult
    = Upload { text : String, page : String, files : List Attachment }
    | PutBack { text : String, files : List Attachment }
    | Unused


type alias Entry =
    { id : String
    , text : String
    , files : List String
    , refused : Maybe String
    , form : Form
    }


{-| Which page snapshot a report's attempts send: AsStored the reference one if
the record holds it, ByReference when the last attempt did so, and Whole once
docket could not rebuild that one.
-}
type Form
    = AsStored
    | ByReference
    | Whole


{-| entries are oldest first; out is the report being read or sent, and wait the
seconds left before the next attempt.
-}
type Queue
    = Queue
        { made : Int
        , entries : List Entry
        , out : Maybe String
        , wait : Maybe Int
        , failures : Int
        , paused : Bool
        }


empty : Queue
empty =
    Queue { made = 0, entries = [], out = Nothing, wait = Nothing, failures = 0, paused = False }


{-| The reports not yet filed, oldest first; waiting says a retry wait runs.
-}
entries : Queue -> List { id : String, text : String, files : List String, refused : Maybe String, waiting : Bool }
entries (Queue queue) =
    List.map
        (\e -> { id = e.id, text = e.text, files = e.files, refused = e.refused, waiting = queue.wait /= Nothing })
        queue.entries


{-| Adds a report of this page at the end, to be stored with its files and page
snapshot.
-}
file : String -> { text : String, files : List Attachment, page : String, refPage : String } -> Queue -> ( Queue, List Encode.Value )
file pageId report (Queue queue) =
    let
        n : Int
        n =
            queue.made + 1

        id : String
        id =
            pageId ++ ":r" ++ String.fromInt n

        entry : Entry
        entry =
            { id = id, text = report.text, files = List.map .name report.files, refused = Nothing, form = AsStored }

        put : Encode.Value
        put =
            putOp id { text = report.text, files = report.files, page = report.page, refPage = Just report.refPage }
    in
    sendNext (Queue { queue | made = n, entries = queue.entries ++ [ entry ] })
        |> Tuple.mapSecond ((::) put)


{-| Puts the stored reports the queue does not hold in front of its own.
-}
listed : List Stored -> Queue -> ( Queue, List Encode.Value )
listed stored (Queue queue) =
    if queue.paused then
        ( Queue queue, [] )

    else
        let
            held : List String
            held =
                List.map .id queue.entries

            found : List Entry
            found =
                stored
                    |> List.filter (\s -> not (List.member s.id held))
                    |> List.map (\s -> { id = s.id, text = s.text, files = s.files, refused = Nothing, form = AsStored })
        in
        sendNext (Queue { queue | entries = found ++ queue.entries })


{-| Takes what storage holds of a report; boxFree says a report may be put back.
-}
read : String -> Record -> Bool -> Queue -> ( Queue, List Encode.Value, ReadResult )
read id record boxFree (Queue queue) =
    case ( queue.paused, find id queue.entries ) of
        ( False, Just entry ) ->
            case record of
                Gone ->
                    let
                        ( next, store ) =
                            sendNext (without id (Queue queue))
                    in
                    ( next, store, Unused )

                Unread ->
                    if queue.out == Just id then
                        ( fail (Queue queue), [], Unused )

                    else
                        ( Queue queue, [], Unused )

                Found found ->
                    if queue.out == Just id then
                        attempt entry found (Queue queue)

                    else if entry.refused /= Nothing && boxFree then
                        ( without id (Queue queue), [ removeOp id ], PutBack { text = entry.text, files = found.files } )

                    else
                        ( Queue queue, [], Unused )

        _ ->
            ( Queue queue, [], Unused )


{-| Uploads the report in the form its entry calls for. A record that still
holds the reference form of a report to be sent whole is stored again without it.
-}
attempt : Entry -> { page : String, refPage : Maybe String, files : List Attachment } -> Queue -> ( Queue, List Encode.Value, ReadResult )
attempt entry found queue =
    let
        upload : Form -> String -> ( Queue, List Encode.Value, ReadResult )
        upload form page =
            ( update entry.id (\e -> { e | form = form }) queue
            , []
            , Upload { text = entry.text, page = page, files = found.files }
            )
    in
    case ( entry.form, found.refPage ) of
        ( Whole, Just _ ) ->
            ( queue
            , [ putOp entry.id { text = entry.text, files = found.files, page = found.page, refPage = Nothing } ]
            , Upload { text = entry.text, page = found.page, files = found.files }
            )

        ( Whole, Nothing ) ->
            upload Whole found.page

        ( _, Just refPage ) ->
            upload ByReference refPage

        ( _, Nothing ) ->
            upload AsStored found.page


{-| Takes docket's answer for a report; a blank id, from a reply recorded before
reports had ids, is the oldest one's.
-}
reply : String -> Reply -> Queue -> ( Queue, List Encode.Value )
reply named answer (Queue queue) =
    let
        entry : Maybe Entry
        entry =
            if named == "" then
                List.head queue.entries

            else
                find named queue.entries
    in
    case ( queue.paused, entry ) of
        ( False, Just { id, form } ) ->
            let
                answered : { made : Int, entries : List Entry, out : Maybe String, wait : Maybe Int, failures : Int, paused : Bool }
                answered =
                    { queue
                        | failures = 0
                        , out =
                            if queue.out == Just id then
                                Nothing

                            else
                                queue.out
                    }
            in
            case answer of
                Filed _ ->
                    sendNext (without id (Queue answered))
                        |> Tuple.mapSecond ((::) (removeOp id))

                Refused why ->
                    refuse id why (Queue answered)

                Conflicted why ->
                    if form == ByReference then
                        sendNext (update id (\e -> { e | form = Whole }) (Queue answered))

                    else
                        refuse id why (Queue answered)

                Failed ->
                    ( fail (Queue queue), [] )

        _ ->
            ( Queue queue, [] )


refuse : String -> String -> Queue -> ( Queue, List Encode.Value )
refuse id why queue =
    sendNext (update id (\e -> { e | refused = Just why }) queue)


{-| Asks storage for a refused report, to put it back in the box.
-}
putBack : String -> Queue -> List Encode.Value
putBack id (Queue queue) =
    case ( queue.paused, Maybe.andThen .refused (find id queue.entries) ) of
        ( False, Just _ ) ->
            [ readOp id ]

        _ ->
            []


{-| Drops a report from the queue and from storage.
-}
discard : String -> Queue -> ( Queue, List Encode.Value )
discard id (Queue queue) =
    case ( queue.paused, find id queue.entries ) of
        ( False, Just _ ) ->
            ( without id (Queue queue), [ removeOp id ] )

        _ ->
            ( Queue queue, [] )


{-| Counts a second off the retry wait, reading the next report when it ends.
-}
tick : Queue -> ( Queue, List Encode.Value )
tick (Queue queue) =
    case ( queue.paused, queue.wait ) of
        ( False, Just seconds ) ->
            if seconds <= 1 then
                sendNext (Queue { queue | wait = Nothing })

            else
                ( Queue { queue | wait = Just (seconds - 1) }, [] )

        _ ->
            ( Queue queue, [] )


{-| Whether a wait is counting down, so that the page ticks it.
-}
counting : Queue -> Bool
counting (Queue queue) =
    queue.wait /= Nothing && not queue.paused


{-| The queue of a page restored from a report: the saved reports, paused.
-}
restored : Queue -> Queue -> Queue
restored (Queue live) (Queue saved) =
    Queue { saved | made = live.made, paused = True }


{-| A restored queue without its saved reports; any other is unchanged.
-}
discardRestored : Queue -> Queue
discardRestored (Queue queue) =
    if queue.paused then
        Queue { made = queue.made, entries = [], out = Nothing, wait = Nothing, failures = 0, paused = False }

    else
        Queue queue


{-| Reads the oldest report not refused, when none is out and no wait runs.
-}
sendNext : Queue -> ( Queue, List Encode.Value )
sendNext (Queue queue) =
    let
        next : Maybe Entry
        next =
            queue.entries
                |> List.filter (\e -> e.refused == Nothing)
                |> List.head
    in
    case ( queue.out, queue.wait, next ) of
        ( Nothing, Nothing, Just entry ) ->
            ( Queue { queue | out = Just entry.id }, [ readOp entry.id ] )

        _ ->
            ( Queue queue, [] )


fail : Queue -> Queue
fail (Queue queue) =
    let
        failures : Int
        failures =
            queue.failures + 1
    in
    Queue { queue | out = Nothing, failures = failures, wait = Just (Sync.retryWait failures) }


find : String -> List Entry -> Maybe Entry
find id held =
    List.head (List.filter (\e -> e.id == id) held)


update : String -> (Entry -> Entry) -> Queue -> Queue
update id change (Queue queue) =
    let
        changed : Entry -> Entry
        changed e =
            if e.id == id then
                change e

            else
                e
    in
    Queue { queue | entries = List.map changed queue.entries }


without : String -> Queue -> Queue
without id (Queue queue) =
    Queue
        { queue
            | entries = List.filter (\e -> e.id /= id) queue.entries
            , out =
                if queue.out == Just id then
                    Nothing

                else
                    queue.out
        }


putOp : String -> { text : String, files : List Attachment, page : String, refPage : Maybe String } -> Encode.Value
putOp id record =
    let
        refPage : List ( String, Encode.Value )
        refPage =
            record.refPage
                |> Maybe.map (\page -> [ ( "refPage", Encode.string page ) ])
                |> Maybe.withDefault []
    in
    Encode.object
        [ ( "put"
          , Encode.object
                ([ ( "id", Encode.string id )
                 , ( "text", Encode.string record.text )
                 , ( "files", Encode.list .value record.files )
                 , ( "page", Encode.string record.page )
                 ]
                    ++ refPage
                )
          )
        ]


readOp : String -> Encode.Value
readOp id =
    Encode.object [ ( "read", Encode.string id ) ]


removeOp : String -> Encode.Value
removeOp id =
    Encode.object [ ( "remove", Encode.string id ) ]


encodeStored : Stored -> Encode.Value
encodeStored stored =
    Encode.object
        [ ( "id", Encode.string stored.id )
        , ( "text", Encode.string stored.text )
        , ( "files", Encode.list Encode.string stored.files )
        ]


storedDecoder : Decoder Stored
storedDecoder =
    Decode.map3 Stored
        (Decode.field "id" Decode.string)
        (Decode.field "text" Decode.string)
        (Decode.field "files" (Decode.list Decode.string))


{-| The queue as the page saves it; Nothing when it is empty and was never used.
-}
encode : Queue -> Maybe Encode.Value
encode (Queue queue) =
    if Queue queue == empty then
        Nothing

    else
        Just
            (Encode.object
                [ ( "made", Encode.int queue.made )
                , ( "entries", Encode.list encodeEntry queue.entries )
                , ( "out", encodeMaybe Encode.string queue.out )
                , ( "wait", encodeMaybe Encode.int queue.wait )
                , ( "failures", Encode.int queue.failures )
                , ( "paused", Encode.bool queue.paused )
                ]
            )


encodeEntry : Entry -> Encode.Value
encodeEntry entry =
    Encode.object
        [ ( "id", Encode.string entry.id )
        , ( "text", Encode.string entry.text )
        , ( "files", Encode.list Encode.string entry.files )
        , ( "refused", encodeMaybe Encode.string entry.refused )
        ]


encodeMaybe : (a -> Encode.Value) -> Maybe a -> Encode.Value
encodeMaybe encoder value =
    Maybe.map encoder value |> Maybe.withDefault Encode.null


{-| Reads back what encode wrote. The form each report sends is not saved: a
queue read back is paused and sends nothing.
-}
decoder : Decoder Queue
decoder =
    Decode.map6
        (\made held out wait failures paused ->
            Queue { made = made, entries = held, out = out, wait = wait, failures = failures, paused = paused }
        )
        (Decode.field "made" Decode.int)
        (Decode.field "entries"
            (Decode.list
                (Decode.map4 (\id text files refused -> { id = id, text = text, files = files, refused = refused, form = AsStored })
                    (Decode.field "id" Decode.string)
                    (Decode.field "text" Decode.string)
                    (Decode.field "files" (Decode.list Decode.string))
                    (Decode.field "refused" (Decode.nullable Decode.string))
                )
            )
        )
        (Decode.field "out" (Decode.nullable Decode.string))
        (Decode.field "wait" (Decode.nullable Decode.int))
        (Decode.field "failures" Decode.int)
        (Decode.field "paused" Decode.bool)
