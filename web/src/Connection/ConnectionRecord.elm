module Connection.ConnectionRecord exposing (Event(..), Finding(..), Msg(..), Outcome(..), Record, answered, changedLoad, checked, connectionRecordAtStart, connectionRecordTidyAtStart, connectionRecordWriteAtStart, connectionTestedMsg, failed, happened, init, load, pageEventSeenMsg, report, reportStep, storingConnection, tested, update)

{-| The record of how the page's last loads got through to docket: when each
load was hidden, shown or reloaded, and its runs of failed checks with the tests
made during them. Every function here is pure and takes each time as an
argument. A run is open while it is the newest of its load's `entries` and has
no answer. Here too are its messages, what the shell is heard to say of it and
how the page hands it to the shell to keep.
-}

import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Flags exposing (Flags, startsFromStorage)
import Kit.Ports as Ports
import Kit.ReportStep as ReportStep
import Time


{-| This page's load, the loads kept when it started, how many runs it has begun
and when its latest test was made.
-}
type Record
    = Record
        { current : Load
        , kept : List Load
        , runs : Int
        , testedAt : Int
        }


type Msg
    = ConnectionTested Int Finding
    | PageEventSeen { event : Event, at : Time.Posix }


type Outcome
    = Timeout
    | NetworkError
    | ServerError


type Event
    = Hidden
    | Shown
    | Reload


{-| What a test found. OtherAnswered holds when the other route answered.
-}
type Finding
    = Offline
    | WorkerAnswered
    | OtherAnswered Time.Posix


{-| Times are milliseconds since 1970. `entries` are the newest first here, and
the oldest first in JSON.
-}
type alias Load =
    { page : String
    , at : Int
    , how : String
    , served : String
    , answered : Maybe Int
    , entries : List Entry
    }


type Entry
    = Happened Event Int
    | Failed FailedChecks


type alias FailedChecks =
    { first : Int
    , last : Int
    , answered : Maybe Int
    , outcomes : Dict String Tally
    , tests : Tests
    }


type alias Tally =
    { count : Int
    , shortest : Int
    , longest : Int
    }


type alias Tests =
    { made : Int
    , offline : Int
    , worker : Int
    , other : Int
    , otherFirst : Maybe Int
    }


loadsKept : Int
loadsKept =
    8


entriesKept : Int
entriesKept =
    20


testInterval : Int
testInterval =
    30000


{-| The record of the load of this page id. kept is the text storage held as it
started; a load in it that cannot be read is passed over.
-}
init : String -> { kept : Maybe String, at : Int, how : String, served : String } -> Record
init page start =
    Record
        { current = { page = page, at = start.at, how = start.how, served = start.served, answered = Nothing, entries = [] }
        , kept = heldLoads start.kept
        , runs = 0
        , testedAt = 0
        }


{-| Counts a failed check in the open run, or in the run an answer ended when
the check was sent before that answer; otherwise it begins a run. The number is
that of the run a test is now due for.
-}
failed : Outcome -> { sent : Time.Posix, ended : Time.Posix } -> Record -> ( Record, Maybe Int )
failed outcome check (Record record) =
    let
        sent : Int
        sent =
            Time.posixToMillis check.sent

        ended : Int
        ended =
            Time.posixToMillis check.ended

        ( runs, run, older ) =
            case record.current.entries of
                (Failed held) :: rest ->
                    if Maybe.withDefault True (Maybe.map (\answer -> sent < answer) held.answered) then
                        ( record.runs, counted outcome sent ended held, rest )

                    else
                        ( record.runs + 1, counted outcome sent ended (newRun sent ended), record.current.entries )

                entries ->
                    ( record.runs + 1, counted outcome sent ended (newRun sent ended), entries )

        due : Bool
        due =
            testDue ended record.testedAt run
    in
    ( Record
        { record
            | current = withEntries (Failed (testMade due run) :: older) record.current
            , runs = runs
            , testedAt =
                if due then
                    ended

                else
                    record.testedAt
        }
    , if due then
        Just runs

      else
        Nothing
    )


{-| A test is due with a run's second failed check, and then 30 s after the
last one. An ended run makes none.
-}
testDue : Int -> Int -> FailedChecks -> Bool
testDue now testedAt run =
    let
        failures : Int
        failures =
            Dict.foldl (\_ tally total -> total + tally.count) 0 run.outcomes
    in
    run.answered == Nothing && failures >= 2 && (run.tests.made == 0 || now - testedAt >= testInterval)


testMade : Bool -> FailedChecks -> FailedChecks
testMade made run =
    if made then
        let
            tests : Tests
            tests =
                run.tests
        in
        { run | tests = { tests | made = tests.made + 1 } }

    else
        run


newRun : Int -> Int -> FailedChecks
newRun sent ended =
    { first = sent
    , last = ended
    , answered = Nothing
    , outcomes = Dict.empty
    , tests = { made = 0, offline = 0, worker = 0, other = 0, otherFirst = Nothing }
    }


counted : Outcome -> Int -> Int -> FailedChecks -> FailedChecks
counted outcome sent ended run =
    let
        millis : Int
        millis =
            ended - sent

        add : Maybe Tally -> Maybe Tally
        add held =
            case held of
                Just tally ->
                    Just { count = tally.count + 1, shortest = min tally.shortest millis, longest = max tally.longest millis }

                Nothing ->
                    Just { count = 1, shortest = millis, longest = millis }
    in
    { run
        | first = min run.first sent
        , last = max run.last ended
        , outcomes = Dict.update (outcomeName outcome) add run.outcomes
    }


{-| Keeps the newest of those given, the newest first.
-}
withEntries : List Entry -> Load -> Load
withEntries entries current =
    { current | entries = List.take entriesKept entries }


{-| An answered check. The first is the load's answer, and it ends an open run.
-}
answered : Time.Posix -> Record -> Record
answered time (Record record) =
    let
        millis : Int
        millis =
            Time.posixToMillis time

        current : Load
        current =
            record.current

        entries : List Entry
        entries =
            case current.entries of
                (Failed run) :: older ->
                    Failed { run | answered = Just (Maybe.withDefault millis run.answered) } :: older

                other ->
                    other
    in
    Record { record | current = { current | answered = Just (Maybe.withDefault millis current.answered), entries = entries } }


happened : Event -> Time.Posix -> Record -> Record
happened event time (Record record) =
    Record { record | current = withEntries (Happened event (Time.posixToMillis time) :: record.current.entries) record.current }


{-| Adds what a test found to its run, unless that run has ended.
-}
tested : Int -> Finding -> Record -> Record
tested run finding (Record record) =
    case record.current.entries of
        (Failed open) :: older ->
            if run == record.runs && open.answered == Nothing then
                Record { record | current = withEntries (Failed { open | tests = found finding open.tests } :: older) record.current }

            else
                Record record

        _ ->
            Record record


found : Finding -> Tests -> Tests
found finding tests =
    case finding of
        Offline ->
            { tests | offline = tests.offline + 1 }

        WorkerAnswered ->
            { tests | worker = tests.worker + 1 }

        OtherAnswered time ->
            { tests | other = tests.other + 1, otherFirst = Just (Maybe.withDefault (Time.posixToMillis time) tests.otherFirst) }


{-| This page's load, as storage is to keep it.
-}
load : Record -> Encode.Value
load (Record record) =
    encodeLoad record.current


{-| What a report takes: the loads kept at the start and this one, the last 8.
-}
report : Record -> Encode.Value
report (Record record) =
    Encode.list encodeLoad (lastLoads (record.kept ++ [ record.current ]))


lastLoads : List a -> List a
lastLoads loads =
    List.drop (List.length loads - loadsKept) loads


heldLoads : Maybe String -> List Load
heldLoads held =
    held
        |> Maybe.andThen (Decode.decodeString (Decode.list (Decode.maybe loadDecoder)) >> Result.toMaybe)
        |> Maybe.withDefault []
        |> List.filterMap identity


outcomeName : Outcome -> String
outcomeName outcome =
    case outcome of
        Timeout ->
            "timeout"

        NetworkError ->
            "network-error"

        ServerError ->
            "5xx"


eventName : Event -> String
eventName event =
    case event of
        Hidden ->
            "hidden"

        Shown ->
            "shown"

        Reload ->
            "reload"


encodeLoad : Load -> Encode.Value
encodeLoad held =
    Encode.object
        [ ( "page", Encode.string held.page )
        , ( "at", Encode.int held.at )
        , ( "how", Encode.string held.how )
        , ( "served", Encode.string held.served )
        , ( "answered", encodeTime held.answered )
        , ( "entries", Encode.list encodeEntry (List.reverse held.entries) )
        ]


encodeEntry : Entry -> Encode.Value
encodeEntry entry =
    case entry of
        Happened event time ->
            Encode.object [ ( eventName event, Encode.int time ) ]

        Failed run ->
            Encode.object [ ( "failed", encodeRun run ) ]


encodeRun : FailedChecks -> Encode.Value
encodeRun run =
    Encode.object
        [ ( "first", Encode.int run.first )
        , ( "last", Encode.int run.last )
        , ( "answered", encodeTime run.answered )
        , ( "outcomes", Encode.dict identity encodeTally run.outcomes )
        , ( "tests"
          , Encode.object
                [ ( "made", Encode.int run.tests.made )
                , ( "offline", Encode.int run.tests.offline )
                , ( "worker", Encode.int run.tests.worker )
                , ( "other", Encode.int run.tests.other )
                , ( "otherFirst", encodeTime run.tests.otherFirst )
                ]
          )
        ]


encodeTally : Tally -> Encode.Value
encodeTally tally =
    Encode.object
        [ ( "count", Encode.int tally.count )
        , ( "shortest", Encode.int tally.shortest )
        , ( "longest", Encode.int tally.longest )
        ]


encodeTime : Maybe Int -> Encode.Value
encodeTime =
    Maybe.map Encode.int >> Maybe.withDefault Encode.null


loadDecoder : Decoder Load
loadDecoder =
    Decode.map6 Load
        (Decode.field "page" Decode.string)
        (Decode.field "at" Decode.int)
        (Decode.field "how" (wordDecoder [ "navigate", "reload", "back_forward", "other" ]))
        (Decode.field "served" (wordDecoder [ "docket", "worker", "kept-late", "kept-network-error", "kept-5xx", "kept-other" ]))
        (Decode.field "answered" (Decode.nullable Decode.int))
        (Decode.field "entries" (Decode.map List.reverse (Decode.list entryDecoder)))


wordDecoder : List String -> Decoder String
wordDecoder words =
    Decode.string
        |> Decode.andThen
            (\word ->
                if List.member word words then
                    Decode.succeed word

                else
                    Decode.fail ("unknown word " ++ word)
            )


entryDecoder : Decoder Entry
entryDecoder =
    Decode.oneOf
        (Decode.map Failed (Decode.field "failed" runDecoder)
            :: List.map
                (\event -> Decode.map (Happened event) (Decode.field (eventName event) Decode.int))
                [ Hidden, Shown, Reload ]
        )


runDecoder : Decoder FailedChecks
runDecoder =
    Decode.map5 FailedChecks
        (Decode.field "first" Decode.int)
        (Decode.field "last" Decode.int)
        (Decode.field "answered" (Decode.nullable Decode.int))
        (Decode.field "outcomes" outcomesDecoder)
        (Decode.field "tests" testsDecoder)


outcomesDecoder : Decoder (Dict String Tally)
outcomesDecoder =
    let
        names : List String
        names =
            List.map outcomeName [ Timeout, NetworkError, ServerError ]

        tallyDecoder : Decoder Tally
        tallyDecoder =
            Decode.map3 Tally
                (Decode.field "count" Decode.int)
                (Decode.field "shortest" Decode.int)
                (Decode.field "longest" Decode.int)
    in
    Decode.map (Dict.filter (\name _ -> List.member name names)) (Decode.dict tallyDecoder)


testsDecoder : Decoder Tests
testsDecoder =
    Decode.map5 Tests
        (Decode.field "made" Decode.int)
        (Decode.field "offline" Decode.int)
        (Decode.field "worker" Decode.int)
        (Decode.field "other" Decode.int)
        (Decode.field "otherFirst" (Decode.nullable Decode.int))


{-| The record of a check that ended, failed as outcome says or answered when it
says none, and the run a test is then due for. A page that keeps no record stays
so.
-}
checked : { sent : Time.Posix, ended : Time.Posix } -> Maybe Outcome -> Maybe Record -> ( Maybe Record, Maybe Int )
checked times failure held =
    case held of
        Just record ->
            Tuple.mapFirst Just
                (case failure of
                    Just outcome ->
                        failed outcome times record

                    Nothing ->
                        ( answered times.ended record, Nothing )
                )

        Nothing ->
            ( Nothing, Nothing )


{-| The record after its own message, and the run a test is then due for, which
neither message makes.
-}
update : Msg -> Maybe Record -> ( Maybe Record, Maybe Int )
update msg held =
    let
        add : Record -> Record
        add =
            case msg of
                PageEventSeen seen ->
                    happened seen.event seen.at

                ConnectionTested run finding ->
                    tested run finding
    in
    ( Maybe.map add held, Nothing )


{-| How a report lists the message: not at all.
-}
reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        ConnectionTested _ _ ->
            ReportStep.Unlisted "ConnectionTested"

        PageEventSeen _ ->
            ReportStep.Unlisted "PageEventSeen"


{-| The record of this load; a page that does not take up storage keeps none.
-}
connectionRecordAtStart : Flags -> Maybe Record
connectionRecordAtStart flags =
    if startsFromStorage flags then
        Just (init flags.page flags.connection)

    else
        Nothing


{-| This load as the page writes it to storage when it starts.
-}
connectionRecordWriteAtStart : Flags -> Maybe Encode.Value
connectionRecordWriteAtStart =
    connectionRecordAtStart >> Maybe.map load


{-| The kept text the page was given as it started, and the loads of that text
with this one, which leaves out those that cannot be read.
-}
connectionRecordTidyAtStart : Flags -> Maybe { was : Maybe String, tidied : String }
connectionRecordTidyAtStart flags =
    connectionRecordAtStart flags
        |> Maybe.map (\record -> { was = flags.connection.kept, tidied = Encode.encode 0 (report record) })


{-| Has the shell write this load. tidy is given with the write at the start.
-}
storingConnection : Maybe { was : Maybe String, tidied : String } -> Encode.Value -> Cmd msg
storingConnection tidy written =
    let
        start : { was : Maybe String, tidied : String } -> Encode.Value
        start { was, tidied } =
            Encode.object
                [ ( "was", was |> Maybe.map Encode.string |> Maybe.withDefault Encode.null )
                , ( "tidied", Encode.string tidied )
                ]
    in
    Ports.storeConnection
        (Encode.object
            [ ( "load", written )
            , ( "start", tidy |> Maybe.map start |> Maybe.withDefault Encode.null )
            ]
        )


changedLoad : Maybe Record -> Maybe Record -> Maybe Encode.Value
changedLoad before after =
    if before == after then
        Nothing

    else
        Maybe.map load after


{-| Reads what the shell found in a test of the connection; Nothing for anything
else.
-}
connectionTestedMsg : Decode.Value -> Maybe Msg
connectionTestedMsg value =
    let
        finding : Decoder Finding
        finding =
            Decode.oneOf
                [ Decode.field "offline" (Decode.succeed Offline)
                , Decode.field "worker" (Decode.succeed WorkerAnswered)
                , otherRoute
                ]

        -- A 5xx on the other route is no answer.
        otherRoute : Decoder Finding
        otherRoute =
            Decode.map2 Tuple.pair (Decode.field "other" Decode.int) (Decode.field "status" Decode.int)
                |> Decode.andThen
                    (\( at, status ) ->
                        if status < 500 then
                            Decode.succeed (OtherAnswered (Time.millisToPosix at))

                        else
                            Decode.fail "the other route did not answer"
                    )
    in
    Decode.decodeValue (Decode.map2 ConnectionTested (Decode.field "run" Decode.int) finding) value
        |> Result.toMaybe


{-| Reads an event of the page as the shell saw it; Nothing for anything else.
-}
pageEventSeenMsg : Decode.Value -> Maybe Msg
pageEventSeenMsg value =
    let
        event : String -> Decoder Event
        event name =
            case name of
                "hidden" ->
                    Decode.succeed Hidden

                "shown" ->
                    Decode.succeed Shown

                "reload" ->
                    Decode.succeed Reload

                _ ->
                    Decode.fail ("unknown page event " ++ name)
    in
    Decode.decodeValue
        (Decode.map2 (\seen at -> PageEventSeen { event = seen, at = Time.millisToPosix at })
            (Decode.field "event" Decode.string |> Decode.andThen event)
            (Decode.field "at" Decode.int)
        )
        value
        |> Result.toMaybe
