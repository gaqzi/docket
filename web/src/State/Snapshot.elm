module State.Snapshot exposing (Card, Counts, Detail, Entry, Held(..), ListedReport, Message, Next, Notifications, Progress, Quote, Refusal, Run, RunFlag(..), Running, Session, Slots, Snapshot, Status(..), Unit, Waiting, blockedCount, blockedOnOwner, cardDecoder, decoder, encode, encodeByRef, encodeCard, encodeStatus, hasThreads, idleCount, idleSessions, isGone, landingNote, lineId, liveCards, merge, presentOr, sentCardDecoder, statusDecoder, waitsInTerminal)

{-| The snapshot: everything open, for all projects, as docket last sent it to
the page, and how it is read and saved.
-}

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.RichText as RichText
import Time


type alias Snapshot =
    { seq : Int
    , home : String
    , prefixes : List String
    , units : List Unit
    , running : List Running
    , sessions : List Session
    , undo : Maybe String -- the card of the change an undo would take back
    , notifications : Maybe Notifications
    , schedulerOn : Bool
    , schedulerRuns : List Run
    , schedulerNext : Maybe Next
    , schedulerSlots : Maybe Slots
    , feed : List Entry -- the unread entries, oldest first
    , reports : List ListedReport
    }


{-| A run of the scheduler: its bead, when it started, where it stands and its
flag. A run saved before the page read them has "" and Nothing.
-}
type alias Run =
    { epic : String
    , title : String
    , startedAt : Maybe Time.Posix
    , standing : String
    , flag : Maybe RunFlag
    }


{-| What your attention is called to on a run: that it stays idle after its
nudge, or stopped after its resume, since then, or that it ended, and why.
-}
type RunFlag
    = IdleAfterNudge Time.Posix
    | StoppedAfterResume Time.Posix
    | Ended String


{-| The bead the scheduler starts at the next free slot.
-}
type alias Next =
    { id : String
    , title : String
    }


{-| How many runs of the scheduler may be unfinished at once: the number that
holds, and the cores docket sees, the highest that can be set. `taken` is how
many are, and `held` what docket's last pass found to keep the free ones empty;
a snapshot saved before docket sent them has neither.
-}
type alias Slots =
    { number : Int
    , cores : Int
    , taken : Maybe Int
    , held : Maybe Held
    }


{-| What keeps the free slots empty: the counts of the last pass, or why it
stopped early.
-}
type Held
    = Counted Counts
    | Stopped String


{-| The beads that take no slot, by why, the projects whose beads could not be
read and the first start that was refused.
-}
type alias Counts =
    { waiting : Int
    , startedBefore : Int
    , workedOn : Int
    , onHold : Int
    , inUnmarkedEpic : Int
    , noMarkedSubEpic : Int
    , storyBesideSubEpics : Int
    , emptyEpic : Int
    , startable : Int
    , unreadable : List String
    , refused : Maybe Refusal
    }


{-| A start that was refused: of which bead, and why.
-}
type alias Refusal =
    { id : String
    , why : String
    }


{-| An unread entry of the feed. `at` is when it was posted, `name` the
session's, "" for none, and `project` its folder's whole path.
-}
type alias Entry =
    { id : String
    , at : Time.Posix
    , session : String
    , name : String
    , project : String
    , projectName : String
    , title : String
    , titleDoc : RichText.Doc
    , doc : RichText.Doc
    }


{-| A report not reviewed, or one in a bead not closed. at is when it was filed;
it and text are lost with the report's log file. files are
named for a report with no text, and bead is "" until it went into one.
-}
type alias ListedReport =
    { id : String
    , at : Maybe Time.Posix
    , text : String
    , files : List String
    , bead : String
    }


{-| What docket says to a page that can turn notifications on: the public key to
subscribe with and the addresses of the devices they are on for.
-}
type alias Notifications =
    { key : String
    , devices : List String
    }


type alias Unit =
    { unit : String
    , project : String
    , title : String
    , standing : String
    , step : String
    , waitingOn : String
    , until : String
    , why : String
    , stopped : Bool
    , branch : String
    , land : String
    , leftovers : List String
    , session : String
    , sessionName : String
    , progress : Maybe Progress
    }


{-| How far a dispatch has come, as its record says: stories done out of all of
them, the latest step ("" for none) and the seconds worked and waited on the
owner from started to timedTo, and the seconds worked that each finished story
took, in the order they finished.
-}
type alias Progress =
    { stories : Int
    , storiesDone : Int
    , lastStep : String
    , started : Time.Posix
    , timedTo : Time.Posix
    , worked : Int
    , waited : Int
    , storyTimes : List Int
    }


{-| A session whose process runs. `formerly` holds its former ids; `name`,
`status` and `waitingFor` are empty when its session file gives none; `docket`
is "on", "off" or "unknown".
-}
type alias Running =
    { session : String
    , formerly : List String
    , name : String
    , project : String
    , status : String
    , waitingFor : String
    , docket : String
    , takesMessages : Bool -- docket takes a message for it now
    }


{-| The id of the line a session id shows on: the running session that has or
had the id, else the id itself.
-}
lineId : List Running -> String -> String
lineId running id =
    running
        |> List.filter (\r -> r.session == id || List.member id r.formerly)
        |> List.head
        |> Maybe.map .session
        |> Maybe.withDefault id


{-| Whether the card is out of the owner's hands: sent or withdrawn. Any other is
a thread.
-}
isGone : Card -> Bool
isGone card =
    card.status == Sent || card.status == Withdrawn


liveCards : { a | cards : List Card } -> List Card
liveCards session =
    List.filter (not << isGone) session.cards


{-| Whether the session has a thread: a card open, parked, or answered and not
yet sent. Give it the session as the page draws it.
-}
hasThreads : Session -> Bool
hasThreads session =
    not (List.all isGone session.cards)


{-| What the page says of a session's landing: its land note, else "landing"
while it is landing.
-}
landingNote : { a | landing : Bool, landNote : Maybe String } -> Maybe String
landingNote session =
    case session.landNote of
        Just note ->
            Just note

        Nothing ->
            if session.landing then
                Just "landing"

            else
                Nothing


{-| Whether the session waits for the owner in its terminal.
-}
waitsInTerminal : Running -> Bool
waitsInTerminal running =
    running.status == "waiting"


{-| How many wait on the owner in a terminal: the units blocked there, and each
running session waiting there that has none of those units.
-}
blockedCount : Snapshot -> Int
blockedCount board =
    let
        units : List Unit
        units =
            blockedInTerminal board

        counted : List String
        counted =
            List.map .session units

        hasNoCountedUnit : Running -> Bool
        hasNoCountedUnit running =
            not (List.any (\id -> List.member id counted) (running.session :: running.formerly))

        sessions : List Running
        sessions =
            List.filter (\r -> waitsInTerminal r && hasNoCountedUnit r) board.running
    in
    List.length units + List.length sessions


{-| The sessions docket flags as idle that do not wait in a terminal, in the
snapshot's order. A flag held for a running session's former id is not counted.
-}
idleSessions : Snapshot -> List Session
idleSessions board =
    let
        isIdle : Session -> Bool
        isIdle session =
            (session.session /= "")
                && (session.idleSince /= Nothing)
                && not (List.any (\r -> List.member session.session r.formerly) board.running)
                && not (List.any (\r -> r.session == session.session && waitsInTerminal r) board.running)
    in
    List.filter isIdle board.sessions


{-| How many idle sessions blockedCount does not already count through a unit of
theirs, under their current id or a former one.
-}
idleCount : Snapshot -> Int
idleCount board =
    let
        counted : List String
        counted =
            List.map .session (blockedInTerminal board)

        idsOf : String -> List String
        idsOf id =
            board.running
                |> List.filter (\r -> r.session == id)
                |> List.concatMap .formerly
                |> (::) id
    in
    idleSessions board
        |> List.filter (\s -> not (List.any (\id -> List.member id counted) (idsOf s.session)))
        |> List.length


{-| A live unit that is blocked and waiting on the owner.
-}
blockedOnOwner : Unit -> Bool
blockedOnOwner u =
    not u.stopped && u.standing == "blocked" && u.waitingOn == "human"


{-| The units blocked on the owner whose session has no thread that waits on
docket: one open, parked, or answered and not yet sent.
-}
blockedInTerminal : Snapshot -> List Unit
blockedInTerminal board =
    let
        waitingSessions : List String
        waitingSessions =
            board.sessions
                |> List.filter hasThreads
                |> List.map .session
    in
    List.filter (\u -> blockedOnOwner u && not (List.member u.session waitingSessions)) board.units


type alias Session =
    { session : String
    , project : String
    , cards : List Card
    , waiting : Maybe Waiting -- Nothing unless the session is waiting
    , firstPrompt : Maybe String -- set for a session docket started
    , landing : Bool
    , landNote : Maybe String -- what the page shows in place of "landing"
    , closable : Bool -- docket can close the tab of this session
    , removed : Bool -- a changes reply's word that the session was removed
    , ended : Bool -- the session ended or docket closed it
    , replacedBy : Maybe String -- the session, or else the tab, that replaced it
    , idleSince : Maybe Time.Posix -- set when it went idle with nothing on the docket
    , name : Maybe String -- the session's name; its id stands for none
    , lastPrompt : Maybe String -- the owner's last message, sent while idle
    , lastMessageDoc : RichText.Doc -- its last response, sent while idle; [] for none
    , scheduledFor : Maybe String -- the bead the scheduler started it for
    , messages : List Message -- the owner's, not picked up, oldest first
    }


{-| A message the owner sent a session; batch is its id, change the change id it
was sent with, empty for one sent without.
-}
type alias Message =
    { batch : String
    , text : String
    , change : String
    }


{-| What a waiting session waits for, and its last message, empty for none.
-}
type alias Waiting =
    { waitingFor : String
    , message : String
    , messageDoc : RichText.Doc
    }


type alias Card =
    { id : String
    , source : String
    , briefing : String
    , briefingDoc : RichText.Doc
    , question : String
    , options : List String
    , recommendation : String
    , why : String
    , whyDoc : RichText.Doc
    , details : List Detail
    , status : Status
    , answer : String
    , kind : String
    , follows : Maybe Quote -- the earlier ask this card continues
    , topic : String -- the larger piece of work the source is part of, "" for none
    }


{-| The question and answer of an earlier ask, as plain text; the answer is
empty while there is none. card is that ask's id, empty on a snapshot saved
without it.
-}
type alias Quote =
    { card : String
    , question : String
    , answer : String
    }


type alias Detail =
    { title : String
    , body : String
    , bodyDoc : RichText.Doc
    , option : Maybe String
    }


type Status
    = Open
    | Later
    | Answered
    | Sent
    | Withdrawn


{-| The snapshot with a changes reply merged in. The reply's seq, home,
prefixes, undo, notifications, scheduler switch, runs and slots, units, running
sessions and reports replace the snapshot's. Its cards replace those with the
same id where they stand; new cards go after their session's, and new sessions
after the rest. A session in the reply also replaces the session's project and
what is said of it, such as what it waits for. A session the reply says was
removed is dropped, and not added when the snapshot has none.

What did not change stays the very same value, equal prefixes included: the
view skips redrawing a card by comparing references, so a fresh copy would
redraw it.

-}
merge : Snapshot -> Snapshot -> Snapshot
merge changes board =
    { changes
        | prefixes = keepEqual board.prefixes changes.prefixes
        , sessions = List.foldl mergeSession board.sessions changes.sessions
    }


{-| The held value when the new one equals it, so that its reference stays.
-}
keepEqual : a -> a -> a
keepEqual held new =
    if held == new then
        held

    else
        new


mergeSession : Session -> List Session -> List Session
mergeSession changed sessions =
    if changed.removed then
        List.filter (\s -> s.session /= changed.session) sessions

    else
        upsert .session
            (\old ->
                { old
                    | project = changed.project
                    , cards = List.foldl mergeCard old.cards changed.cards
                    , waiting = keepEqual old.waiting changed.waiting
                    , firstPrompt = changed.firstPrompt
                    , landing = changed.landing
                    , landNote = changed.landNote
                    , closable = changed.closable
                    , ended = changed.ended
                    , replacedBy = changed.replacedBy
                    , idleSince = changed.idleSince
                    , name = changed.name
                    , lastPrompt = changed.lastPrompt
                    , lastMessageDoc = keepEqual old.lastMessageDoc changed.lastMessageDoc
                    , scheduledFor = changed.scheduledFor
                    , messages = changed.messages
                }
            )
            changed
            sessions


mergeCard : Card -> List Card -> List Card
mergeCard changed =
    upsert .id (always changed) changed


{-| Applies replace to the item with the new item's key, or appends the new item
when none has it. The other items stay the same values.
-}
upsert : (a -> String) -> (a -> a) -> a -> List a -> List a
upsert key replace new items =
    if List.any (\item -> key item == key new) items then
        List.map
            (\item ->
                if key item == key new then
                    replace item

                else
                    item
            )
            items

    else
        items ++ [ new ]


decoder : Decoder Snapshot
decoder =
    Decode.map8 Snapshot
        (Decode.field "seq" Decode.int)
        (Decode.oneOf
            [ Decode.field "home" Decode.string
            , Decode.succeed "" -- a snapshot saved before home existed
            ]
        )
        (Decode.oneOf
            [ Decode.field "prefixes" (Decode.list Decode.string)
            , Decode.succeed [] -- a snapshot saved before prefixes existed
            ]
        )
        (Decode.oneOf
            [ Decode.field "units" (Decode.list unitDecoder)
            , Decode.succeed [] -- a snapshot saved before units existed
            ]
        )
        (Decode.oneOf
            [ Decode.field "running" (Decode.list runningDecoder)
            , Decode.succeed [] -- a snapshot saved before running sessions existed
            ]
        )
        (Decode.field "sessions" (Decode.list sessionDecoder))
        (Decode.maybe (Decode.field "undo" Decode.string))
        (Decode.maybe (Decode.field "notifications" notificationsDecoder))
        |> Decode.map2 (|>)
            (Decode.oneOf
                [ Decode.at [ "scheduler", "on" ] Decode.bool
                , Decode.succeed False -- a snapshot saved before the scheduler existed
                ]
            )
        |> Decode.map2 (|>) schedulerRunsDecoder
        |> andMap (presentOr Nothing "scheduler" (presentOr Nothing "next" (Decode.map Just nextDecoder)))
        |> andMap (presentOr Nothing "scheduler" (presentOr Nothing "slots" (Decode.map Just slotsDecoder)))
        |> Decode.map2 (|>)
            (Decode.oneOf
                [ Decode.field "feed" (Decode.list entryDecoder)
                , Decode.succeed [] -- a snapshot saved before the feed existed
                ]
            )
        |> andMap
            (Decode.oneOf
                [ Decode.field "reports" (Decode.list listedReportDecoder)
                , Decode.succeed [] -- a snapshot saved before reports were listed
                ]
            )


entryDecoder : Decoder Entry
entryDecoder =
    Decode.succeed Entry
        |> andMap (Decode.field "id" Decode.string)
        |> andMap (Decode.field "at" (Decode.map Time.millisToPosix Decode.int))
        |> andMap (Decode.field "session" Decode.string)
        |> andMap (Decode.field "name" Decode.string)
        |> andMap (Decode.field "project" Decode.string)
        |> andMap (Decode.field "projectName" Decode.string)
        |> andMap (Decode.field "title" Decode.string)
        |> andMap (Decode.field "titleDoc" RichText.decoder)
        |> andMap (Decode.field "doc" RichText.decoder)


{-| [] when the field is absent. Runs that are present but unreadable fail.
-}
schedulerRunsDecoder : Decoder (List Run)
schedulerRunsDecoder =
    Decode.maybe (Decode.at [ "scheduler", "runs" ] Decode.value)
        |> Decode.andThen
            (\present ->
                case present of
                    Nothing ->
                        Decode.succeed []

                    Just _ ->
                        Decode.at [ "scheduler", "runs" ] (Decode.list runDecoder)
            )


nextDecoder : Decoder Next
nextDecoder =
    Decode.map2 Next (Decode.field "id" Decode.string) (Decode.field "title" Decode.string)


slotsDecoder : Decoder Slots
slotsDecoder =
    Decode.map4 Slots
        (Decode.field "of" Decode.int)
        (Decode.field "cores" Decode.int)
        (presentOr Nothing "taken" (Decode.map Just Decode.int))
        (presentOr Nothing "held" (Decode.map Just heldDecoder))


heldDecoder : Decoder Held
heldDecoder =
    Decode.oneOf
        [ Decode.map Stopped (Decode.field "failed" Decode.string)
        , Decode.map Counted countsDecoder
        ]


countsDecoder : Decoder Counts
countsDecoder =
    Decode.succeed Counts
        |> andMap (Decode.field "waiting" Decode.int)
        |> andMap (Decode.field "startedBefore" Decode.int)
        |> andMap (Decode.field "workedOn" Decode.int)
        |> andMap (Decode.field "onHold" Decode.int)
        |> andMap (Decode.field "inUnmarkedEpic" Decode.int)
        |> andMap (Decode.field "noMarkedSubEpic" Decode.int)
        |> andMap (Decode.field "storyBesideSubEpics" Decode.int)
        |> andMap (Decode.field "emptyEpic" Decode.int)
        |> andMap (Decode.field "startable" Decode.int)
        |> andMap (Decode.field "unreadable" (Decode.list Decode.string))
        |> andMap (presentOr Nothing "refused" (Decode.map Just refusalDecoder))


refusalDecoder : Decoder Refusal
refusalDecoder =
    Decode.map2 Refusal (Decode.field "id" Decode.string) (Decode.field "why" Decode.string)


runDecoder : Decoder Run
runDecoder =
    Decode.map5 Run
        (Decode.field "epic" Decode.string)
        (optionalString "title")
        (presentOr Nothing "startedAt" (Decode.map Just timeDecoder))
        (optionalString "standing")
        (presentOr Nothing "flag" flagDecoder)


{-| What the decoder makes of the field, or the default when the field is
absent; one that is present but unreadable fails.
-}
presentOr : a -> String -> Decoder a -> Decoder a
presentOr default name decoder_ =
    Decode.maybe (Decode.field name Decode.value)
        |> Decode.andThen
            (\present ->
                case present of
                    Nothing ->
                        Decode.succeed default

                    Just _ ->
                        Decode.field name decoder_
            )


{-| Nothing for a flag of a kind the page does not know.
-}
flagDecoder : Decoder (Maybe RunFlag)
flagDecoder =
    Decode.field "kind" Decode.string
        |> Decode.andThen
            (\kind ->
                if kind == idleAfterNudge then
                    Decode.map (IdleAfterNudge >> Just) (Decode.field "at" timeDecoder)

                else if kind == stoppedAfterResume then
                    Decode.map (StoppedAfterResume >> Just) (Decode.field "at" timeDecoder)

                else if kind == endedFlag then
                    Decode.map (Ended >> Just) (optionalString "why")

                else
                    Decode.succeed Nothing
            )


{-| The kind of the flag of a run that stays idle after its nudge.
-}
idleAfterNudge : String
idleAfterNudge =
    "idle after nudge"


stoppedAfterResume : String
stoppedAfterResume =
    "stopped after resume"


{-| The kind of the flag of a run that ended.
-}
endedFlag : String
endedFlag =
    "ended"


{-| A time of a run: docket's RFC 3339 text in UTC, or the epoch milliseconds that
encodeRun writes. Any other text fails.
-}
timeDecoder : Decoder Time.Posix
timeDecoder =
    Decode.oneOf
        [ Decode.map Time.millisToPosix Decode.int
        , Decode.string
            |> Decode.andThen
                (\text ->
                    case instant text of
                        Just at ->
                            Decode.succeed at

                        Nothing ->
                            Decode.fail ("not a time in UTC: " ++ text)
                )
        ]


{-| The instant of an RFC 3339 text in UTC, exactly "YYYY-MM-DDTHH:MM:SSZ";
Nothing for any other text.
-}
instant : String -> Maybe Time.Posix
instant text =
    let
        number : Int -> Int -> Maybe Int
        number from to =
            String.toInt (String.slice from to text)

        digitAsZero : Char -> Char
        digitAsZero char =
            if Char.isDigit char then
                '0'

            else
                char
    in
    if String.map digitAsZero text /= "0000-00-00T00:00:00Z" then
        Nothing

    else
        Maybe.map3
            (\day hour ( minute, second ) ->
                Time.millisToPosix ((((day * 24 + hour) * 60 + minute) * 60 + second) * 1000)
            )
            (Maybe.map3 daysSince1970 (number 0 4) (number 5 7) (number 8 10))
            (number 11 13)
            (Maybe.map2 Tuple.pair (number 14 16) (number 17 19))


{-| The days from 1 January 1970 to that date of the Gregorian calendar, counted
in years that start in March, so that a leap day ends its year.
-}
daysSince1970 : Int -> Int -> Int -> Int
daysSince1970 year month day =
    let
        marchYear : Int
        marchYear =
            if month <= 2 then
                year - 1

            else
                year

        dayOfYear : Int
        dayOfYear =
            (153 * modBy 12 (month + 9) + 2) // 5 + day - 1
    in
    365 * marchYear + marchYear // 4 - marchYear // 100 + marchYear // 400 + dayOfYear - 719468


listedReportDecoder : Decoder ListedReport
listedReportDecoder =
    Decode.map5 ListedReport
        (Decode.field "id" Decode.string)
        (Decode.maybe (Decode.field "at" (Decode.map Time.millisToPosix Decode.int)))
        (optionalString "text")
        (Decode.oneOf [ Decode.field "files" (Decode.list Decode.string), Decode.succeed [] ])
        (optionalString "bead")


encodeListedReport : ListedReport -> Encode.Value
encodeListedReport report =
    Encode.object
        ([ ( "id", Encode.string report.id )
         , ( "text", Encode.string report.text )
         , ( "files", Encode.list Encode.string report.files )
         , ( "bead", Encode.string report.bead )
         ]
            ++ (report.at |> Maybe.map (\at -> [ ( "at", Encode.int (Time.posixToMillis at) ) ]) |> Maybe.withDefault [])
        )


notificationsDecoder : Decoder Notifications
notificationsDecoder =
    Decode.map2 Notifications
        (Decode.field "key" Decode.string)
        (Decode.field "devices" (Decode.list Decode.string))


runningDecoder : Decoder Running
runningDecoder =
    Decode.map8 Running
        (Decode.field "session" Decode.string)
        (Decode.oneOf [ Decode.field "formerly" (Decode.list Decode.string), Decode.succeed [] ])
        (Decode.field "name" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "status" Decode.string)
        (optionalString "waitingFor")
        (Decode.field "docket" Decode.string)
        (Decode.oneOf [ Decode.field "takesMessages" Decode.bool, Decode.succeed False ])


unitDecoder : Decoder Unit
unitDecoder =
    Decode.map7 (\withStopped stopped branch land leftovers session sessionName -> withStopped stopped branch land leftovers session sessionName)
        unitFieldsDecoder
        (Decode.oneOf [ Decode.field "stopped" Decode.bool, Decode.succeed False ])
        (optionalString "branch")
        (optionalString "land")
        (Decode.oneOf [ Decode.field "leftovers" (Decode.list Decode.string), Decode.succeed [] ])
        (optionalString "session")
        (optionalString "sessionName")
        |> andMap (Decode.maybe (Decode.field "progress" progressDecoder))


unitFieldsDecoder : Decoder (Bool -> String -> String -> List String -> String -> String -> Maybe Progress -> Unit)
unitFieldsDecoder =
    Decode.map8 Unit
        (Decode.field "unit" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "standing" Decode.string)
        (Decode.field "step" Decode.string)
        (optionalString "waitingOn")
        (optionalString "until")
        (optionalString "why")


progressDecoder : Decoder Progress
progressDecoder =
    Decode.map8 Progress
        (Decode.field "stories" Decode.int)
        (Decode.field "storiesDone" Decode.int)
        (optionalString "lastStep")
        (Decode.field "started" (Decode.map Time.millisToPosix Decode.int))
        (Decode.field "timedTo" (Decode.map Time.millisToPosix Decode.int))
        (Decode.field "worked" Decode.int)
        (Decode.field "waited" Decode.int)
        (Decode.oneOf [ Decode.field "storyTimes" (Decode.list Decode.int), Decode.succeed [] ])


optionalString : String -> Decoder String
optionalString name =
    Decode.oneOf [ Decode.field name Decode.string, Decode.succeed "" ]


sessionDecoder : Decoder Session
sessionDecoder =
    Decode.map8 Session
        (Decode.field "session" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "cards" (Decode.list cardDecoder))
        waitingFieldDecoder
        (Decode.maybe (Decode.field "firstPrompt" Decode.string))
        (Decode.oneOf [ Decode.field "landing" Decode.bool, Decode.succeed False ])
        (Decode.maybe (Decode.field "landNote" Decode.string))
        (Decode.oneOf [ Decode.field "closable" Decode.bool, Decode.succeed False ])
        |> andMap (Decode.oneOf [ Decode.field "removed" Decode.bool, Decode.succeed False ])
        |> andMap (Decode.oneOf [ Decode.field "ended" Decode.bool, Decode.succeed False ])
        |> andMap (Decode.maybe (Decode.field "replacedBy" Decode.string))
        |> andMap (Decode.maybe (Decode.field "idleSince" (Decode.map Time.millisToPosix Decode.int)))
        |> andMap (Decode.maybe (Decode.field "name" Decode.string))
        |> andMap (Decode.maybe (Decode.field "lastPrompt" Decode.string))
        |> andMap lastMessageDocDecoder
        |> andMap (Decode.maybe (Decode.field "scheduledFor" Decode.string))
        |> andMap (Decode.oneOf [ Decode.field "messages" (Decode.list messageDecoder), Decode.succeed [] ])


messageDecoder : Decoder Message
messageDecoder =
    Decode.map3 Message
        (Decode.field "batch" Decode.string)
        (Decode.field "text" Decode.string)
        (optionalString "change")


{-| [] when the field is absent. A tree that is present but unreadable fails.
-}
lastMessageDocDecoder : Decoder RichText.Doc
lastMessageDocDecoder =
    Decode.maybe (Decode.field "lastMessageDoc" Decode.value)
        |> Decode.andThen
            (\present ->
                case present of
                    Nothing ->
                        Decode.succeed []

                    Just _ ->
                        Decode.field "lastMessageDoc" RichText.decoder
            )


{-| Nothing when the field is absent. A flag that is present but unreadable fails.
-}
waitingFieldDecoder : Decoder (Maybe Waiting)
waitingFieldDecoder =
    Decode.maybe (Decode.field "waiting" Decode.value)
        |> Decode.andThen
            (\present ->
                case present of
                    Nothing ->
                        Decode.succeed Nothing

                    Just _ ->
                        Decode.map Just (Decode.field "waiting" waitingDecoder)
            )


waitingDecoder : Decoder Waiting
waitingDecoder =
    Decode.map2 Tuple.pair
        (Decode.field "waitingFor" Decode.string)
        (optionalString "message")
        |> Decode.andThen
            (\( waitingFor, message ) ->
                Decode.map (Waiting waitingFor message) (messageDocDecoder message)
            )


{-| No message has no tree, where `docOr` would give it an empty paragraph.
-}
messageDocDecoder : String -> Decoder RichText.Doc
messageDocDecoder message =
    if message == "" then
        Decode.succeed []

    else
        docOr "messageDoc" message


cardDecoder : Decoder Card
cardDecoder =
    cardReadAs (Decode.field "status" statusDecoder) (Decode.field "answer" Decode.string)


{-| Reads a card as GET /api/threads/{id} answers it, with no status and no answer:
it is read as sent and with no answer.
-}
sentCardDecoder : Decoder Card
sentCardDecoder =
    cardReadAs (Decode.succeed Sent) (Decode.succeed "")


cardReadAs : Decoder Status -> Decoder String -> Decoder Card
cardReadAs status answer =
    Decode.map2 Tuple.pair
        (Decode.oneOf [ Decode.field "briefing" Decode.string, Decode.field "blocks" Decode.string ])
        (Decode.field "why" Decode.string)
        |> Decode.andThen (\( briefing, why ) -> cardWith status answer briefing why)


cardWith : Decoder Status -> Decoder String -> String -> String -> Decoder Card
cardWith status answer briefing why =
    Decode.succeed Card
        |> andMap (Decode.field "id" Decode.string)
        |> andMap (Decode.field "source" Decode.string)
        |> andMap (Decode.succeed briefing)
        |> andMap (docOr "briefingDoc" briefing)
        |> andMap (Decode.field "question" Decode.string)
        |> andMap (Decode.field "options" (Decode.list Decode.string))
        |> andMap (Decode.field "recommendation" Decode.string)
        |> andMap (Decode.succeed why)
        |> andMap (docOr "whyDoc" why)
        |> andMap (Decode.field "details" (Decode.list detailDecoder))
        |> andMap status
        |> andMap answer
        -- "" on a snapshot saved before kinds existed
        |> andMap (optionalString "kind")
        |> andMap followsFieldDecoder
        -- "" on a snapshot saved before topics existed, and on a card with none
        |> andMap (optionalString "topic")


{-| Nothing when the field is absent. A quote that is present but unreadable
fails.
-}
followsFieldDecoder : Decoder (Maybe Quote)
followsFieldDecoder =
    Decode.maybe (Decode.field "follows" Decode.value)
        |> Decode.andThen
            (\present ->
                case present of
                    Nothing ->
                        Decode.succeed Nothing

                    Just _ ->
                        Decode.map Just (Decode.field "follows" quoteDecoder)
            )


quoteDecoder : Decoder Quote
quoteDecoder =
    Decode.map3 Quote
        (optionalString "card")
        (Decode.field "question" Decode.string)
        (Decode.field "answer" Decode.string)


{-| The tree under a field, or the tree of the raw text when the field is
absent. A tree that is present but unreadable, null included, fails.
-}
docOr : String -> String -> Decoder RichText.Doc
docOr name text =
    Decode.maybe (Decode.field name Decode.value)
        |> Decode.andThen
            (\present ->
                case present of
                    Nothing ->
                        Decode.succeed (RichText.fromText text)

                    Just tree ->
                        case Decode.decodeValue RichText.decoder tree of
                            Ok doc ->
                                Decode.succeed doc

                            Err err ->
                                Decode.fail ("the tree under " ++ name ++ " is unreadable: " ++ Decode.errorToString err)
            )


andMap : Decoder a -> Decoder (a -> b) -> Decoder b
andMap =
    Decode.map2 (|>)


detailDecoder : Decoder Detail
detailDecoder =
    Decode.field "body" Decode.string
        |> Decode.andThen
            (\body ->
                Decode.map4 Detail
                    (Decode.field "title" Decode.string)
                    (Decode.succeed body)
                    (docOr "bodyDoc" body)
                    (Decode.maybe (Decode.field "option" Decode.string))
            )


statusDecoder : Decoder Status
statusDecoder =
    Decode.string
        |> Decode.andThen
            (\s ->
                case s of
                    "open" ->
                        Decode.succeed Open

                    "later" ->
                        Decode.succeed Later

                    "answered" ->
                        Decode.succeed Answered

                    "sent" ->
                        Decode.succeed Sent

                    "withdrawn" ->
                        Decode.succeed Withdrawn

                    _ ->
                        Decode.fail ("unknown card status " ++ s)
            )


{-| The JSON the server serves for the snapshot; the inverse of decoder.
-}
encode : Snapshot -> Encode.Value
encode =
    encodeWith encodeCard


{-| The snapshot as encode writes it, but with each card named by its id,
status, while docket may not hold it, answer and, when it has a quote, the
quote's answer. Docket fills the cards back in.
-}
encodeByRef : Snapshot -> Encode.Value
encodeByRef =
    encodeWith encodeCardRef


encodeWith : (Card -> Encode.Value) -> Snapshot -> Encode.Value
encodeWith cardEncoder board =
    Encode.object
        ([ ( "seq", Encode.int board.seq )
         , ( "home", Encode.string board.home )
         , ( "prefixes", Encode.list Encode.string board.prefixes )
         , ( "sessions", Encode.list (encodeSession cardEncoder) board.sessions )
         , ( "units", Encode.list encodeUnit board.units )
         , ( "running", Encode.list encodeRunning board.running )
         , ( "reports", Encode.list encodeListedReport board.reports )
         ]
            ++ (board.undo |> Maybe.map (\card -> [ ( "undo", Encode.string card ) ]) |> Maybe.withDefault [])
            ++ (board.notifications |> Maybe.map (\held -> [ ( "notifications", encodeNotifications held ) ]) |> Maybe.withDefault [])
            ++ (if board.schedulerOn || not (List.isEmpty board.schedulerRuns) || board.schedulerNext /= Nothing || board.schedulerSlots /= Nothing then
                    [ ( "scheduler"
                      , Encode.object
                            ([ ( "on", Encode.bool board.schedulerOn )
                             , ( "runs", Encode.list encodeRun board.schedulerRuns )
                             ]
                                ++ (board.schedulerNext |> Maybe.map (\next -> [ ( "next", encodeNext next ) ]) |> Maybe.withDefault [])
                                ++ (board.schedulerSlots |> Maybe.map (\slots -> [ ( "slots", encodeSlots slots ) ]) |> Maybe.withDefault [])
                            )
                      )
                    ]

                else
                    []
               )
            ++ (if List.isEmpty board.feed then
                    []

                else
                    [ ( "feed", Encode.list encodeEntry board.feed ) ]
               )
        )


encodeNext : Next -> Encode.Value
encodeNext next =
    Encode.object [ ( "id", Encode.string next.id ), ( "title", Encode.string next.title ) ]


encodeSlots : Slots -> Encode.Value
encodeSlots slots =
    Encode.object
        ([ ( "of", Encode.int slots.number ), ( "cores", Encode.int slots.cores ) ]
            ++ (slots.taken |> Maybe.map (\taken -> [ ( "taken", Encode.int taken ) ]) |> Maybe.withDefault [])
            ++ (slots.held |> Maybe.map (\held -> [ ( "held", encodeHeld held ) ]) |> Maybe.withDefault [])
        )


encodeHeld : Held -> Encode.Value
encodeHeld held =
    case held of
        Stopped failed ->
            Encode.object [ ( "failed", Encode.string failed ) ]

        Counted counts ->
            Encode.object
                ([ ( "waiting", Encode.int counts.waiting )
                 , ( "startedBefore", Encode.int counts.startedBefore )
                 , ( "workedOn", Encode.int counts.workedOn )
                 , ( "onHold", Encode.int counts.onHold )
                 , ( "inUnmarkedEpic", Encode.int counts.inUnmarkedEpic )
                 , ( "noMarkedSubEpic", Encode.int counts.noMarkedSubEpic )
                 , ( "storyBesideSubEpics", Encode.int counts.storyBesideSubEpics )
                 , ( "emptyEpic", Encode.int counts.emptyEpic )
                 , ( "startable", Encode.int counts.startable )
                 , ( "unreadable", Encode.list Encode.string counts.unreadable )
                 ]
                    ++ (counts.refused |> Maybe.map (\refused -> [ ( "refused", encodeRefusal refused ) ]) |> Maybe.withDefault [])
                )


encodeRefusal : Refusal -> Encode.Value
encodeRefusal refused =
    Encode.object [ ( "id", Encode.string refused.id ), ( "why", Encode.string refused.why ) ]


encodeRun : Run -> Encode.Value
encodeRun run =
    Encode.object
        ([ ( "epic", Encode.string run.epic )
         , ( "title", Encode.string run.title )
         , ( "standing", Encode.string run.standing )
         ]
            ++ (run.startedAt |> Maybe.map (\at -> [ ( "startedAt", encodeTime at ) ]) |> Maybe.withDefault [])
            ++ (run.flag |> Maybe.map (\flag -> [ ( "flag", encodeFlag flag ) ]) |> Maybe.withDefault [])
        )


encodeFlag : RunFlag -> Encode.Value
encodeFlag flag =
    case flag of
        IdleAfterNudge at ->
            Encode.object [ ( "kind", Encode.string idleAfterNudge ), ( "at", encodeTime at ) ]

        StoppedAfterResume at ->
            Encode.object [ ( "kind", Encode.string stoppedAfterResume ), ( "at", encodeTime at ) ]

        Ended why ->
            Encode.object [ ( "kind", Encode.string endedFlag ), ( "why", Encode.string why ) ]


encodeTime : Time.Posix -> Encode.Value
encodeTime =
    Time.posixToMillis >> Encode.int


encodeEntry : Entry -> Encode.Value
encodeEntry entry =
    Encode.object
        [ ( "id", Encode.string entry.id )
        , ( "at", Encode.int (Time.posixToMillis entry.at) )
        , ( "session", Encode.string entry.session )
        , ( "name", Encode.string entry.name )
        , ( "project", Encode.string entry.project )
        , ( "projectName", Encode.string entry.projectName )
        , ( "title", Encode.string entry.title )
        , ( "titleDoc", RichText.encode entry.titleDoc )
        , ( "doc", RichText.encode entry.doc )
        ]


encodeNotifications : Notifications -> Encode.Value
encodeNotifications notifications =
    Encode.object
        [ ( "key", Encode.string notifications.key )
        , ( "devices", Encode.list Encode.string notifications.devices )
        ]


encodeRunning : Running -> Encode.Value
encodeRunning running =
    Encode.object
        ([ ( "session", Encode.string running.session )
         , ( "formerly", Encode.list Encode.string running.formerly )
         , ( "name", Encode.string running.name )
         , ( "project", Encode.string running.project )
         , ( "status", Encode.string running.status )
         , ( "waitingFor", Encode.string running.waitingFor )
         , ( "docket", Encode.string running.docket )
         ]
            ++ (if running.takesMessages then
                    [ ( "takesMessages", Encode.bool True ) ]

                else
                    []
               )
        )


encodeUnit : Unit -> Encode.Value
encodeUnit unit =
    Encode.object
        ([ ( "unit", Encode.string unit.unit )
         , ( "project", Encode.string unit.project )
         , ( "title", Encode.string unit.title )
         , ( "standing", Encode.string unit.standing )
         , ( "step", Encode.string unit.step )
         , ( "waitingOn", Encode.string unit.waitingOn )
         , ( "until", Encode.string unit.until )
         , ( "why", Encode.string unit.why )
         , ( "stopped", Encode.bool unit.stopped )
         , ( "branch", Encode.string unit.branch )
         , ( "land", Encode.string unit.land )
         , ( "leftovers", Encode.list Encode.string unit.leftovers )
         , ( "session", Encode.string unit.session )
         , ( "sessionName", Encode.string unit.sessionName )
         ]
            ++ (unit.progress |> Maybe.map (\progress -> [ ( "progress", encodeProgress progress ) ]) |> Maybe.withDefault [])
        )


encodeProgress : Progress -> Encode.Value
encodeProgress progress =
    Encode.object
        ([ ( "stories", Encode.int progress.stories )
         , ( "storiesDone", Encode.int progress.storiesDone )
         , ( "started", Encode.int (Time.posixToMillis progress.started) )
         , ( "timedTo", Encode.int (Time.posixToMillis progress.timedTo) )
         , ( "worked", Encode.int progress.worked )
         , ( "waited", Encode.int progress.waited )
         , ( "storyTimes", Encode.list Encode.int progress.storyTimes )
         ]
            ++ (if progress.lastStep == "" then
                    []

                else
                    [ ( "lastStep", Encode.string progress.lastStep ) ]
               )
        )


encodeSession : (Card -> Encode.Value) -> Session -> Encode.Value
encodeSession cardEncoder session =
    Encode.object
        ([ ( "session", Encode.string session.session )
         , ( "project", Encode.string session.project )
         , ( "cards", Encode.list cardEncoder session.cards )
         ]
            ++ (session.waiting |> Maybe.map (\waiting -> [ ( "waiting", encodeWaiting waiting ) ]) |> Maybe.withDefault [])
            ++ (session.firstPrompt |> Maybe.map (\prompt -> [ ( "firstPrompt", Encode.string prompt ) ]) |> Maybe.withDefault [])
            ++ (if session.landing then
                    [ ( "landing", Encode.bool True ) ]

                else
                    []
               )
            ++ (session.landNote |> Maybe.map (\note -> [ ( "landNote", Encode.string note ) ]) |> Maybe.withDefault [])
            ++ (if session.closable then
                    [ ( "closable", Encode.bool True ) ]

                else
                    []
               )
            ++ (if session.removed then
                    [ ( "removed", Encode.bool True ) ]

                else
                    []
               )
            ++ (if session.ended then
                    [ ( "ended", Encode.bool True ) ]

                else
                    []
               )
            ++ (session.replacedBy |> Maybe.map (\successor -> [ ( "replacedBy", Encode.string successor ) ]) |> Maybe.withDefault [])
            ++ (session.idleSince |> Maybe.map (\since -> [ ( "idleSince", Encode.int (Time.posixToMillis since) ) ]) |> Maybe.withDefault [])
            ++ (session.name |> Maybe.map (\name -> [ ( "name", Encode.string name ) ]) |> Maybe.withDefault [])
            ++ (session.lastPrompt |> Maybe.map (\prompt -> [ ( "lastPrompt", Encode.string prompt ) ]) |> Maybe.withDefault [])
            ++ (if List.isEmpty session.lastMessageDoc then
                    []

                else
                    [ ( "lastMessageDoc", RichText.encode session.lastMessageDoc ) ]
               )
            ++ (session.scheduledFor |> Maybe.map (\bead -> [ ( "scheduledFor", Encode.string bead ) ]) |> Maybe.withDefault [])
            ++ (if List.isEmpty session.messages then
                    []

                else
                    [ ( "messages", Encode.list encodeMessage session.messages ) ]
               )
        )


encodeMessage : Message -> Encode.Value
encodeMessage message =
    Encode.object
        ([ ( "batch", Encode.string message.batch ), ( "text", Encode.string message.text ) ]
            ++ (if message.change == "" then
                    []

                else
                    [ ( "change", Encode.string message.change ) ]
               )
        )


encodeWaiting : Waiting -> Encode.Value
encodeWaiting waiting =
    Encode.object
        [ ( "waitingFor", Encode.string waiting.waitingFor )
        , ( "message", Encode.string waiting.message )
        , ( "messageDoc", RichText.encode waiting.messageDoc )
        ]


encodeCard : Card -> Encode.Value
encodeCard card =
    Encode.object
        ([ ( "id", Encode.string card.id )
         , ( "source", Encode.string card.source )
         , ( "briefing", Encode.string card.briefing )
         , ( "briefingDoc", RichText.encode card.briefingDoc )
         , ( "question", Encode.string card.question )
         , ( "options", Encode.list Encode.string card.options )
         , ( "recommendation", Encode.string card.recommendation )
         , ( "why", Encode.string card.why )
         , ( "whyDoc", RichText.encode card.whyDoc )
         , ( "details", Encode.list encodeDetail card.details )
         , ( "status", encodeStatus card.status )
         , ( "answer", Encode.string card.answer )
         , ( "kind", Encode.string card.kind )
         ]
            ++ (card.follows |> Maybe.map (\quote -> [ ( "follows", encodeQuote quote ) ]) |> Maybe.withDefault [])
            ++ (if card.topic == "" then
                    []

                else
                    [ ( "topic", Encode.string card.topic ) ]
               )
        )


encodeQuote : Quote -> Encode.Value
encodeQuote quote =
    Encode.object
        [ ( "card", Encode.string quote.card )
        , ( "question", Encode.string quote.question )
        , ( "answer", Encode.string quote.answer )
        ]


encodeCardRef : Card -> Encode.Value
encodeCardRef card =
    let
        answer : List ( String, Encode.Value )
        answer =
            case card.status of
                Sent ->
                    []

                Withdrawn ->
                    []

                _ ->
                    [ ( "answer", Encode.string card.answer ) ]

        follows : List ( String, Encode.Value )
        follows =
            card.follows
                |> Maybe.map (\quote -> [ ( "follows", Encode.object [ ( "answer", Encode.string quote.answer ) ] ) ])
                |> Maybe.withDefault []
    in
    Encode.object
        ([ ( "cardRef", Encode.string card.id )
         , ( "status", encodeStatus card.status )
         ]
            ++ answer
            ++ follows
        )


encodeDetail : Detail -> Encode.Value
encodeDetail detail =
    Encode.object
        ([ ( "title", Encode.string detail.title )
         , ( "body", Encode.string detail.body )
         , ( "bodyDoc", RichText.encode detail.bodyDoc )
         ]
            ++ (detail.option |> Maybe.map (\o -> [ ( "option", Encode.string o ) ]) |> Maybe.withDefault [])
        )


encodeStatus : Status -> Encode.Value
encodeStatus =
    statusName >> Encode.string


statusName : Status -> String
statusName status =
    case status of
        Open ->
            "open"

        Later ->
            "later"

        Answered ->
            "answered"

        Sent ->
            "sent"

        Withdrawn ->
            "withdrawn"
