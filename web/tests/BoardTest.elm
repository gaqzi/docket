module BoardTest exposing (suite)

import Board exposing (Status(..))
import Expect
import Fixtures
import Json.Decode as Decode
import Json.Encode as Encode
import RichText
import Test exposing (Test, describe, test)
import Time


suite : Test
suite =
    describe "Board"
        [ describe "the card an undo would take back"
            [ test "is the reply's undo" <|
                \_ ->
                    Decode.decodeString Board.decoder """{"seq":2,"sessions":[],"undo":"c3"}"""
                        |> Result.map .undo
                        |> Expect.equal (Ok (Just "c3"))
            , test "is none when the reply leaves it out" <|
                \_ ->
                    Decode.decodeString Board.decoder """{"seq":2,"sessions":[]}"""
                        |> Result.map .undo
                        |> Expect.equal (Ok Nothing)
            , describe "is kept by encode, and left out when none"
                (List.map
                    (\( name, undo, want ) ->
                        test name <|
                            \_ ->
                                Board.encode { seq = 2, home = "", running = [], prefixes = [], units = [], sessions = [], notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = undo }
                                    |> Decode.decodeValue (Decode.maybe (Decode.field "undo" Decode.string))
                                    |> Expect.equal (Ok want)
                    )
                    [ ( "a card", Just "c3", Just "c3" ), ( "none", Nothing, Nothing ) ]
                )
            , test "is the changes reply's after a merge, gone when it has none" <|
                \_ ->
                    Board.merge { seq = 3, home = "", running = [], prefixes = [], units = [], sessions = [], notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing }
                        { seq = 2, home = "", running = [], prefixes = [], units = [], sessions = [], notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Just "c3" }
                        |> .undo
                        |> Expect.equal Nothing
            ]
        , decoderSuite
        , encodeSuite
        , startedSuite
        , runningSuite
        , messagesSuite
        , idleSuite
        ]


idleSuite : Test
idleSuite =
    describe "the sessions that count as idle"
        [ describe "are the flagged ones that do not wait in a terminal, in the board's order"
            (List.map
                (\( title, ( running, sessions ), want ) ->
                    test title <|
                        \_ ->
                            Board.idleSessions (idleBoard running [] sessions)
                                |> Expect.equal want
                )
                [ ( "a flagged session with no running process is one", ( [], [ flagged "s1" ] ), [ flagged "s1" ] )
                , ( "so is one whose process runs and does not wait", ( [ Fixtures.running "s1" ], [ flagged "s1" ] ), [ flagged "s1" ] )
                , ( "one that waits in its terminal is not", ( [ waitingInTerminal "s1" ], [ flagged "s1" ] ), [] )
                , ( "a flag held for a running session's former id is not", ( [ goneOnAs "new" "s1" ], [ flagged "s1" ] ), [] )
                , ( "an unflagged session is left out, and the others keep their order"
                  , ( [], [ flagged "s2", unflagged "s3", flagged "s1" ] )
                  , [ flagged "s2", flagged "s1" ]
                  )
                ]
            )
        , describe "are counted, unless a unit blocked in the terminal already counts them"
            (List.map
                (\( title, ( running, units, sessions ), want ) ->
                    test title <|
                        \_ ->
                            Board.idleCount (idleBoard running units sessions)
                                |> Expect.equal want
                )
                [ ( "none when no session is flagged", ( [], [], [ unflagged "s1" ] ), 0 )
                , ( "each of two", ( [], [], [ flagged "s1", flagged "s2" ] ), 2 )
                , ( "not one with a blocked unit", ( [], [ blocked "s1" "dk-1" ], [ flagged "s1" ] ), 0 )
                , ( "not one with a unit blocked under its former id"
                  , ( [ goneOnAs "new" "old" ], [ blocked "old" "dk-1" ], [ flagged "new" ] )
                  , 0
                  )
                , ( "one whose unit is not blocked", ( [], [ Fixtures.unitIn "docket" "s1" "dk-1" ], [ flagged "s1" ] ), 1 )
                , ( "one with units in two projects, once"
                  , ( [], [ Fixtures.unitIn "docket" "s1" "dk-1", Fixtures.unitIn "blog" "s1" "bl-1" ], [ flagged "s1" ] )
                  , 1
                  )
                , ( "the one of two that has no blocked unit", ( [], [ blocked "s1" "dk-1" ], [ flagged "s1", flagged "s2" ] ), 1 )
                , ( "not a running session without docket whose file says idle, which is not flagged", ( [ withoutDocket "s2" ], [], [ flagged "s1" ] ), 1 )
                ]
            )
        ]


idleBoard : List Board.Running -> List Board.Unit -> List Board.Session -> Board.Board
idleBoard running units sessions =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", prefixes = [], units = units, running = running, sessions = sessions }


unflagged : String -> Board.Session
unflagged id =
    let
        held : Board.Session
        held =
            Fixtures.session []
    in
    { held | session = id }


flagged : String -> Board.Session
flagged id =
    let
        held : Board.Session
        held =
            unflagged id
    in
    { held | idleSince = Just (Time.millisToPosix 1798281720000) }


waitingInTerminal : String -> Board.Running
waitingInTerminal id =
    let
        base : Board.Running
        base =
            Fixtures.running id
    in
    { base | status = "waiting" }


withoutDocket : String -> Board.Running
withoutDocket id =
    let
        base : Board.Running
        base =
            Fixtures.running id
    in
    { base | status = "idle", docket = "off" }


goneOnAs : String -> String -> Board.Running
goneOnAs id former =
    let
        base : Board.Running
        base =
            Fixtures.running id
    in
    { base | formerly = [ former ] }


blocked : String -> String -> Board.Unit
blocked session id =
    let
        u : Board.Unit
        u =
            Fixtures.unitIn "docket" session id
    in
    { u | standing = "blocked", waitingOn = "human" }


runningSuite : Test
runningSuite =
    describe "the running sessions"
        [ test "are read from the reply, waitingFor and formerly empty when absent" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":2,"sessions":[],"running":[
                    {"session":"s1","formerly":["s0"],"name":"Fix fonts","project":"shop","status":"waiting","waitingFor":"permission prompt","docket":"off"},
                    {"session":"s2","name":"","project":"docket","status":"","docket":"unknown"}
                ]}"""
                    |> Result.map .running
                    |> Expect.equal
                        (Ok
                            [ fontsSession
                            , { session = "s2", formerly = [], name = "", project = "docket", status = "", waitingFor = "", docket = "unknown", takesMessages = False }
                            ]
                        )
        , describe "are kept by the encoding that is read back"
            (List.map
                (\( name, encode ) ->
                    test name <|
                        \_ ->
                            let
                                board : Board.Board
                                board =
                                    runningBoard [ fontsSession, Fixtures.running "s2" ]
                            in
                            encode board
                                |> Decode.decodeValue Board.decoder
                                |> Expect.equal (Ok board)
                )
                [ ( "Board.encode", Board.encode )
                , ( "Board.encodeByRef", Board.encodeByRef )
                ]
            )
        , test "are the changes reply's after a merge" <|
            \_ ->
                Board.merge (runningBoard [ Fixtures.running "s2" ]) (runningBoard [ fontsSession ])
                    |> .running
                    |> Expect.equal [ Fixtures.running "s2" ]
        ]


fontsSession : Board.Running
fontsSession =
    { session = "s1", formerly = [ "s0" ], name = "Fix fonts", project = "shop", status = "waiting", waitingFor = "permission prompt", docket = "off", takesMessages = False }


runningBoard : List Board.Running -> Board.Board
runningBoard running =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", prefixes = [], units = [], running = running, sessions = [] }


startedSuite : Test
startedSuite =
    describe "a session docket started"
        [ describe "is read with its first prompt and what the reply says of its landing and its mark"
            (List.map
                (\( name, fields, want ) ->
                    test name <|
                        \_ ->
                            Decode.decodeString Board.decoder ("""{"seq":2,"sessions":[{"session":"s2","project":"/work/docket","cards":[],"firstPrompt":"fix it\"""" ++ fields ++ "}]}")
                                |> Result.map .sessions
                                |> Expect.equal (Ok [ want ])
                )
                [ ( "nothing of a landing", "", started )
                , ( "that it is landing", ",\"landing\":true", landing )
                , ( "a land note", ",\"landNote\":\"waiting for hand-off\"", noted )
                , ( "that its tab can be closed", ",\"closable\":true", closable )
                , ( "that it ended", ",\"ended\":true", ended )
                , ( "what it was replaced by", ",\"replacedBy\":\"s3\"", replaced )
                , ( "since when it is idle", ",\"idleSince\":1798195320000", idle )
                , ( "the bead the scheduler started it for", ",\"scheduledFor\":\"al-e\"", scheduled )
                ]
            )
        , describe "keeps what docket says of it through encode and decoder"
            (List.map
                (\( name, session ) ->
                    test name <|
                        \_ ->
                            Board.encode (startedBoard [ session ])
                                |> Decode.decodeValue Board.decoder
                                |> Expect.equal (Ok (startedBoard [ session ]))
                )
                [ ( "that it is landing", landing )
                , ( "its land note", noted )
                , ( "that its tab can be closed", closable )
                , ( "that it ended", ended )
                , ( "what it was replaced by", replaced )
                , ( "since when it is idle", idle )
                , ( "the bead the scheduler started it for", scheduled )
                ]
            )
        , describe "takes its project, first prompt, landing, mark, idle time and scheduled bead from a merge"
            (List.map
                (\( name, held, changed ) ->
                    test name <|
                        \_ ->
                            Board.merge (startedBoard [ changed ]) (startedBoard held)
                                |> .sessions
                                |> Expect.equal [ changed ]
                )
                [ ( "as a session new to the board", [], started )
                , ( "as a session the board already holds", [ { started | firstPrompt = Nothing } ], started )
                , ( "as a session the board holds that is now landing", [ started ], landing )
                , ( "as a session the board holds as landing that no longer is", [ landing ], started )
                , ( "as a session the board holds as landing that now has a land note", [ landing ], noted )
                , ( "as a session the board holds with a land note that is plain landing again", [ noted ], landing )
                , ( "as a session the board holds whose tab can now be closed", [ started ], closable )
                , ( "as a session the board holds as closable that no longer is", [ closable ], started )
                , ( "as a session the board holds that has now ended", [ started ], ended )
                , ( "as a session the board holds as ended that no longer is", [ ended ], started )
                , ( "as a session the board holds that is now replaced", [ started ], replacedByTab )
                , ( "as a session the board holds as replaced by a tab whose session has now reported in", [ replacedByTab ], replaced )
                , ( "as a session the board holds that is now idle", [ started ], idle )
                , ( "as a session the board holds as idle that no longer is", [ idle ], started )
                , ( "as a session the board holds that the scheduler now says it started", [ started ], scheduled )
                , ( "as a session the board holds under another project", [ { started | project = "/work/other" } ], started )
                ]
            )
        ]


started : Board.Session
started =
    { session = "s2", project = "/work/docket", cards = [], waiting = Nothing, firstPrompt = Just "fix it", landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }


landing : Board.Session
landing =
    { started | landing = True }


noted : Board.Session
noted =
    { started | landNote = Just "waiting for hand-off" }


closable : Board.Session
closable =
    { started | closable = True }


ended : Board.Session
ended =
    { started | ended = True }


replacedByTab : Board.Session
replacedByTab =
    { started | replacedBy = Just "tab-9" }


replaced : Board.Session
replaced =
    { started | replacedBy = Just "s3" }


idle : Board.Session
idle =
    { started | idleSince = Just (Time.millisToPosix 1798195320000) }


scheduled : Board.Session
scheduled =
    { started | scheduledFor = Just "al-e" }


startedBoard : List Board.Session -> Board.Board
startedBoard sessions =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [], units = [], sessions = sessions }


decoderSuite : Test
decoderSuite =
    describe "Board.decoder"
        [ test "decodes the GET /api/board reply with its seq, sessions and cards" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":3,"units":[],"sessions":[{"session":"s1","project":"/work/p","cards":[
                          {"id":"c1","source":"story-1","question":"Which port?","options":["8080","9090"],"briefing":"the server story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"open","answer":"","kind":"bug"}
                        ]}]}
                        """

                    want : Board.Board
                    want =
                        { notifications = Nothing
                        , reports = []
                        , schedulerOn = False
                        , schedulerRuns = []
                        , feed = []
                        , undo = Nothing
                        , seq = 3
                        , home = ""
                        , running = []
                        , prefixes = []
                        , units = []
                        , sessions =
                            [ { session = "s1"
                              , project = "/work/p"
                              , cards =
                                    [ { id = "c1"
                                      , source = "story-1"
                                      , question = "Which port?"
                                      , briefing = "the server story"
                                      , briefingDoc = RichText.fromText "the server story"
                                      , options = [ "8080", "9090" ]
                                      , recommendation = "Use 8080"
                                      , why = "It is free."
                                      , whyDoc = RichText.fromText "It is free."
                                      , details = []
                                      , status = Open
                                      , answer = ""
                                      , kind = "bug"
                                      , follows = Nothing
                                      }
                                    ]
                              , waiting = Nothing
                              , firstPrompt = Nothing
                              , landing = False
                              , landNote = Nothing
                              , closable = False
                              , removed = False
                              , ended = False
                              , replacedBy = Nothing
                              , idleSince = Nothing
                              , name = Nothing
                              , lastPrompt = Nothing
                              , lastMessageDoc = []
                              , scheduledFor = Nothing
                              , messages = []
                              }
                            ]
                        }
                in
                Decode.decodeString Board.decoder json
                    |> Expect.equal (Ok want)
        , test "decodes what a card follows, a blank id for a quote saved without one, and Nothing when the key is absent" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c2","source":"a","briefing":"b","question":"Q","options":["x"],"recommendation":"x","why":"w","details":[],"status":"open","answer":"","follows":{"card":"c1","question":"Which host?","answer":"localhost"}},
                          {"id":"c3","source":"a","briefing":"b","question":"Q","options":["x"],"recommendation":"x","why":"w","details":[],"status":"open","answer":""},
                          {"id":"c4","source":"a","briefing":"b","question":"Q","options":["x"],"recommendation":"x","why":"w","details":[],"status":"open","answer":"","follows":{"question":"Which port?","answer":""}}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map .follows)
                    |> Expect.equal (Ok [ Just { card = "c1", question = "Which host?", answer = "localhost" }, Nothing, Just { card = "", question = "Which port?", answer = "" } ])
        , test "a quote that is present but unreadable fails the board and is never dropped" <|
            \_ ->
                Decode.decodeString Board.decoder (cardBoard "\"briefing\":\"b\",\"why\":\"w\",\"follows\":{\"card\":\"c1\",\"answer\":\"localhost\"}," plainDetail)
                    |> Expect.err
        , test "a card saved before kinds existed has a blank one" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":1,"sessions":[{"session":"s1","project":"p","cards":[{"id":"c1","source":"a","question":"Q","options":["x"],"briefing":"b","recommendation":"x","why":"w","details":[],"status":"open","answer":""}]}]}"""
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map .kind)
                    |> Expect.equal (Ok [ "" ])
        , test "decodes a card that holds blocks and no briefing as its briefing" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q","options":["x"],"blocks":"the server story","recommendation":"x","why":"w","details":[],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map .briefing)
                    |> Expect.equal (Ok [ "the server story" ])
        , test "decodes a card that holds both briefing and blocks as its briefing" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q","options":["x"],"briefing":"new","blocks":"old","recommendation":"x","why":"w","details":[],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map .briefing)
                    |> Expect.equal (Ok [ "new" ])
        , test "decodes a card's details as title and body" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c5","source":"a","briefing":"b","question":"Which log level?","options":["info","debug"],"recommendation":"info","why":"w","details":[{"title":"Today","body":"We log everything at info."},{"title":"Cost","body":"None."}],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.concatMap .details)
                    |> Expect.equal
                        (Ok
                            [ { title = "Today", body = "We log everything at info.", bodyDoc = RichText.fromText "We log everything at info.", option = Nothing }
                            , { title = "Cost", body = "None.", bodyDoc = RichText.fromText "None.", option = Nothing }
                            ]
                        )
        , test "decodes a detail's option when it has one and Nothing when it has none" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c5","source":"a","briefing":"b","question":"Which port?","options":["8080","9090"],"recommendation":"8080","why":"w","details":[{"title":"Why 9090","body":"Free.","option":"9090"},{"title":"Today","body":"We use 4747."}],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.concatMap .details)
                    |> Expect.equal
                        (Ok
                            [ { title = "Why 9090", body = "Free.", bodyDoc = RichText.fromText "Free.", option = Just "9090" }
                            , { title = "Today", body = "We use 4747.", bodyDoc = RichText.fromText "We use 4747.", option = Nothing }
                            ]
                        )
        , test "decodes a card's briefingDoc, whyDoc and a detail's bodyDoc as trees" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","briefing":"b *x*","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"b "},{"kind":"emphasis","inlines":[{"kind":"text","text":"x"}]}]}],"question":"Q","options":["x"],"recommendation":"x","why":"- one","whyDoc":[{"kind":"list","ordered":false,"items":[{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"}]}]}]}],"details":[{"title":"T","body":"`go`","bodyDoc":[{"kind":"paragraph","inlines":[{"kind":"code","text":"go"}]}]}],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map (\c -> ( c.briefingDoc, c.whyDoc, List.map .bodyDoc c.details )))
                    |> Expect.equal
                        (Ok
                            [ ( [ RichText.Paragraph [ RichText.Text "b ", RichText.Emphasis [ RichText.Text "x" ] ] ]
                              , [ RichText.ListBlock { ordered = False, start = 0, items = [ { task = Nothing, blocks = [ RichText.Paragraph [ RichText.Text "one" ] ] } ] } ]
                              , [ [ RichText.Paragraph [ RichText.Code "go" ] ] ]
                              )
                            ]
                        )
        , test "a card with no tree fields gets the tree of its raw texts, lines kept" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","briefing":"Where it stands.\\nWhat waits.","question":"Q","options":["x"],"recommendation":"x","why":"Because.","details":[{"title":"T","body":"One\\nTwo"}],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map (\c -> ( c.briefingDoc, c.whyDoc, List.map .bodyDoc c.details )))
                    |> Expect.equal
                        (Ok
                            [ ( RichText.fromText "Where it stands.\nWhat waits."
                              , RichText.fromText "Because."
                              , [ RichText.fromText "One\nTwo" ]
                              )
                            ]
                        )
        , test "a card holding the legacy blocks and no briefing gets the tree of those blocks" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q","options":["x"],"blocks":"the server story","recommendation":"x","why":"w","details":[],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map .briefingDoc)
                    |> Expect.equal (Ok [ RichText.fromText "the server story" ])
        , test "a card with a tree for its why only gets the fallback for the rest" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","briefing":"b","question":"Q","options":["x"],"recommendation":"x","why":"w","whyDoc":[{"kind":"rule"}],"details":[],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map (\c -> ( c.briefingDoc, c.whyDoc )))
                    |> Expect.equal (Ok [ ( RichText.fromText "b", [ RichText.Rule ] ) ])
        , describe "a tree that is present but unreadable fails the board and never falls back to the raw text"
            (List.concatMap failsOnUnreadable
                [ ( "whyDoc", \tree -> cardBoard ("\"briefing\":\"b\",\"why\":\"w\",\"whyDoc\":" ++ tree ++ ",") plainDetail )
                , ( "briefingDoc", \tree -> cardBoard ("\"briefing\":\"b\",\"briefingDoc\":" ++ tree ++ ",\"why\":\"w\",") plainDetail )
                , ( "messageDoc", \tree -> "{\"seq\":1,\"sessions\":[{\"session\":\"s1\",\"project\":\"p\",\"cards\":[],\"waiting\":{\"waitingFor\":\"w\",\"message\":\"m\",\"messageDoc\":" ++ tree ++ "}}]}" )
                , ( "bodyDoc", \tree -> cardBoard plainTexts ("\"title\":\"T\",\"body\":\"B\",\"bodyDoc\":" ++ tree) )
                ]
            )
        , unitDecodeSuite
        , test "decodes a board without units as no units" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":4,"sessions":[]}"""
                    |> Expect.equal (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 4, home = "", running = [], prefixes = [], units = [], sessions = [] })
        , test "decodes the notifications of a board that can turn them on" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":4,"sessions":[],"notifications":{"key":"public-key","devices":["https://push.example/1"]}}"""
                    |> Expect.equal (Ok { notifications = Just { key = "public-key", devices = [ "https://push.example/1" ] }, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 4, home = "", running = [], prefixes = [], units = [], sessions = [] })
        , describe "decodes whether docket says the scheduler is on"
            (List.map
                (\( name, json, on ) ->
                    test name <|
                        \_ ->
                            Decode.decodeString Board.decoder json
                                |> Expect.equal (Ok { notifications = Nothing, reports = [], schedulerOn = on, schedulerRuns = [], feed = [], undo = Nothing, seq = 4, home = "", running = [], prefixes = [], units = [], sessions = [] })
                )
                [ ( "on", """{"seq":4,"sessions":[],"scheduler":{"on":true}}""", True )
                , ( "off", """{"seq":4,"sessions":[],"scheduler":{"on":false}}""", False )
                ]
            )
        , test "decodes of each scheduler run its bead and, for one idle after its nudge alone, the flag's time" <|
            \_ ->
                let
                    run : String -> String -> String
                    run epic flag =
                        "{\"epic\":\"" ++ epic ++ "\",\"title\":\"A title\",\"project\":\"/work/docket\",\"token\":\"t1\",\"startedAt\":\"2020-01-01T09:00:00Z\",\"standing\":\"working\"" ++ flag ++ "}"
                in
                Decode.decodeString Board.decoder
                    ("{\"seq\":4,\"sessions\":[],\"scheduler\":{\"on\":true,\"runs\":["
                        ++ String.join ","
                            [ run "al-a" ""
                            , run "al-b" ",\"flag\":{\"kind\":\"ended\",\"at\":\"2020-01-01T10:00:00Z\",\"why\":\"its tab closed\"}"
                            , run "al-c" ",\"flag\":{\"kind\":\"idle after nudge\",\"at\":\"2020-01-01T10:20:00Z\"}"
                            ]
                        ++ "]}}"
                    )
                    |> Result.map .schedulerRuns
                    |> Expect.equal
                        (Ok
                            [ { epic = "al-a", stuckAt = Nothing }
                            , { epic = "al-b", stuckAt = Nothing }
                            , { epic = "al-c", stuckAt = Just (Time.millisToPosix 1577874000000) }
                            ]
                        )
        , describe "rejects a board with an idle flag whose time is unreadable"
            (List.map
                (\( name, at ) ->
                    test name <|
                        \_ ->
                            Decode.decodeString Board.decoder ("{\"seq\":4,\"sessions\":[],\"scheduler\":{\"on\":true,\"runs\":[{\"epic\":\"al-c\",\"flag\":{\"kind\":\"idle after nudge\",\"at\":\"" ++ at ++ "\"}}]}}")
                                |> Expect.err
                )
                [ ( "as a text that is no time", "soon" )
                , ( "as a time that is not in UTC", "2020-01-01T12:20:00+02:00" )
                ]
            )
        , test "decodes an empty board" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":0,"units":[],"sessions":[]}"""
                    |> Expect.equal (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 0, home = "", running = [], prefixes = [], units = [], sessions = [] })
        , test "decodes the statuses answered and sent with their answer" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":5,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q1","options":["x"],"briefing":"the server story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"answered","answer":"x"},
                          {"id":"c2","source":"a","question":"Q2","options":["y"],"briefing":"the server story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"sent","answer":"y"}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map (\c -> ( c.status, c.answer )))
                    |> Expect.equal (Ok [ ( Answered, "x" ), ( Sent, "y" ) ])
        , test "decodes the status withdrawn" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":7,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","briefing":"b","question":"Q","options":["x"],"recommendation":"x","why":"w","details":[],"status":"withdrawn","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map .status)
                    |> Expect.equal (Ok [ Withdrawn ])
        , test "decodes the status later with no answer" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":6,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c2","source":"a","briefing":"b","question":"Q","options":["x","y"],"recommendation":"x","why":"w","details":[],"status":"later","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map (\c -> ( c.status, c.answer )))
                    |> Expect.equal (Ok [ ( Later, "" ) ])
        , describe "a session's waiting"
            (List.map
                (\( name, fields, want ) ->
                    test name <|
                        \_ ->
                            Decode.decodeString Board.decoder ("{\"seq\":1,\"sessions\":[{\"session\":\"s1\",\"project\":\"p\",\"cards\":[],\"waiting\":{" ++ fields ++ "}}]}")
                                |> Result.map (.sessions >> List.map .waiting)
                                |> Expect.equal (Ok [ Just want ])
                )
                [ ( "keeps its message and the message's tree"
                  , "\"waitingFor\":\"permission prompt\",\"message\":\"m\",\"messageDoc\":[{\"kind\":\"rule\"}]"
                  , { waitingFor = "permission prompt", message = "m", messageDoc = [ RichText.Rule ] }
                  )
                , ( "with no tree gets the tree of its raw message"
                  , "\"waitingFor\":\"permission prompt\",\"message\":\"One\\nTwo\""
                  , { waitingFor = "permission prompt", message = "One\nTwo", messageDoc = RichText.fromText "One\nTwo" }
                  )
                , ( "with no message has an empty one"
                  , "\"waitingFor\":\"input needed\""
                  , { waitingFor = "input needed", message = "", messageDoc = [] }
                  )
                ]
            )
        , test "rejects a card whose status is unknown" <|
            \_ ->
                let
                    json : String
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q","options":[],"briefing":"the server story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"bogus","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        ]


failsOnUnreadable : ( String, String -> String ) -> List Test
failsOnUnreadable ( field, boardWith ) =
    List.map
        (\( shape, tree ) ->
            test (field ++ " that is " ++ shape) <|
                \_ ->
                    Decode.decodeString Board.decoder (boardWith tree)
                        |> Expect.err
        )
        [ ( "a list holding an unknown kind", "[{\"kind\":\"nonsense\"}]" )
        , ( "a string", "\"text\"" )
        , ( "null", "null" )
        ]


{-| A board of one card: the card's leading fields (each ending in a comma), then its one detail's fields.
-}
cardBoard : String -> String -> String
cardBoard cardFields detailFields =
    "{\"seq\":1,\"units\":[],\"sessions\":[{\"session\":\"s1\",\"project\":\"p\",\"cards\":[{\"id\":\"c1\",\"source\":\"a\","
        ++ cardFields
        ++ "\"question\":\"Q\",\"options\":[\"x\"],\"recommendation\":\"x\",\"details\":[{"
        ++ detailFields
        ++ "}],\"status\":\"open\",\"answer\":\"\"}]}]}"


plainTexts : String
plainTexts =
    "\"briefing\":\"b\",\"why\":\"w\","


plainDetail : String
plainDetail =
    "\"title\":\"T\",\"body\":\"B\""


encodeSuite : Test
encodeSuite =
    describe "Board.encode"
        [ test "is the inverse of Board.decoder for every status, details and options" <|
            \_ ->
                let
                    c : Board.Card
                    c =
                        { id = "c1"
                        , source = "story-1"
                        , briefing = "the server story"
                        , briefingDoc = RichText.fromText "the server story"
                        , question = "Which port?"
                        , options = [ "8080", "9090" ]
                        , recommendation = "Use 8080"
                        , why = "It is free."
                        , whyDoc = RichText.fromText "It is free."
                        , details = [ { title = "Today", body = "We use 4747.", bodyDoc = RichText.fromText "We use 4747.", option = Nothing } ]
                        , status = Open
                        , answer = ""
                        , kind = "security"
                        , follows = Nothing
                        }

                    board : Board.Board
                    board =
                        { notifications = Nothing
                        , schedulerOn = False
                        , reports = []
                        , schedulerRuns = []
                        , feed = []
                        , undo = Nothing
                        , seq = 7
                        , home = ""
                        , running = []
                        , prefixes = []
                        , units = []
                        , sessions =
                            [ { session = "s1"
                              , project = "/work/p"
                              , cards =
                                    [ c
                                    , { c | id = "c2", status = Later, follows = Just { card = "c1", question = "Which host?", answer = "" } }
                                    , { c | id = "c3", status = Answered, answer = "9090", follows = Just { card = "", question = "Which host?\nAnd why?", answer = "localhost\nIt is near." } }
                                    , { c | id = "c4", status = Sent, answer = "x", details = [] }
                                    , { c | id = "c5", status = Withdrawn }
                                    ]
                              , waiting = Nothing
                              , firstPrompt = Nothing
                              , landing = False
                              , landNote = Nothing
                              , closable = False
                              , removed = False
                              , ended = False
                              , replacedBy = Nothing
                              , idleSince = Nothing
                              , name = Nothing
                              , lastPrompt = Nothing
                              , lastMessageDoc = []
                              , scheduledFor = Nothing
                              , messages = []
                              }
                            , { session = "s2", project = "/work/q", cards = [], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }
                            ]
                        }
                in
                Board.encode board
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok board)
        , test "keeps a listed report's time, text, files and bead" <|
            \_ ->
                let
                    board : Board.Board
                    board =
                        { notifications = Nothing, reports = [ { id = "r3", at = Just (Time.millisToPosix 1798296187123), text = "We need a log", files = [ "shot.png", "trace.log" ], bead = "dk-7" } ], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [] }
                in
                Board.encode board
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok board)
        , test "keeps a session's word that it was removed" <|
            \_ ->
                let
                    board : Board.Board
                    board =
                        { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ { session = "s1", project = "p", cards = [], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = True, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] } ] }
                in
                Board.encode board
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok board)
        , describe "keeps a scheduler that is on, so the page's saved board round-trips"
            (List.map
                (\( name, encode ) ->
                    test name <|
                        \_ ->
                            let
                                board : Board.Board
                                board =
                                    { notifications = Nothing, schedulerOn = True, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [], reports = [] }
                            in
                            encode board
                                |> Decode.decodeValue Board.decoder
                                |> Expect.equal (Ok board)
                )
                [ ( "written by encode", Board.encode ), ( "written by encodeByRef", Board.encodeByRef ) ]
            )
        , describe "keeps the scheduler's runs and their idle flags, whether it is on or off"
            (List.concatMap
                (\( name, encode ) ->
                    List.map
                        (\( state, on ) ->
                            test (name ++ " with the scheduler " ++ state) <|
                                \_ ->
                                    let
                                        board : Board.Board
                                        board =
                                            { notifications = Nothing, reports = [], schedulerOn = on, schedulerRuns = [ { epic = "al-a", stuckAt = Nothing }, { epic = "al-c", stuckAt = Just (Time.millisToPosix 1577874000000) } ], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [] }
                                    in
                                    encode board
                                        |> Decode.decodeValue Board.decoder
                                        |> Expect.equal (Ok board)
                        )
                        [ ( "on", True ), ( "off", False ) ]
                )
                [ ( "written by encode", Board.encode ), ( "written by encodeByRef", Board.encodeByRef ) ]
            )
        , describe "keeps a session's waiting, so the page's saved board round-trips"
            (List.map
                (\( name, encode ) ->
                    test name <|
                        \_ ->
                            let
                                board : Board.Board
                                board =
                                    { notifications = Nothing
                                    , reports = []
                                    , schedulerOn = False
                                    , schedulerRuns = []
                                    , feed = []
                                    , undo = Nothing
                                    , seq = 1
                                    , home = ""
                                    , running = []
                                    , prefixes = []
                                    , units = []
                                    , sessions =
                                        [ { session = "s1", project = "p", cards = [], waiting = Just { waitingFor = "permission prompt", message = "m", messageDoc = [ RichText.Rule ] }, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }
                                        , { session = "s2", project = "q", cards = [], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }
                                        ]
                                    }
                            in
                            encode board
                                |> Decode.decodeValue Board.decoder
                                |> Expect.equal (Ok board)
                )
                [ ( "written by encode", Board.encode ), ( "written by encodeByRef", Board.encodeByRef ) ]
            )
        , test "writes a card's briefing under briefing and not blocks" <|
            \_ ->
                Board.encode { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ { session = "s1", project = "p", cards = [ { id = "c1", source = "a", briefing = "the server story", briefingDoc = RichText.fromText "the server story", question = "Q", options = [ "x" ], recommendation = "x", why = "w", whyDoc = RichText.fromText "w", details = [], status = Open, answer = "", kind = "", follows = Nothing } ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] } ] }
                    |> Encode.encode 0
                    |> Expect.all
                        [ String.contains "\"briefing\":\"the server story\"" >> Expect.equal True
                        , String.contains "\"blocks\"" >> Expect.equal False
                        ]
        , test "writes a card's trees and a detail's tree, and decoder reads them back" <|
            \_ ->
                let
                    c : Board.Card
                    c =
                        { id = "c1"
                        , source = "a"
                        , briefing = "b"
                        , briefingDoc = [ RichText.Paragraph [ RichText.Strong [ RichText.Text "b" ] ] ]
                        , question = "Q"
                        , options = [ "x" ]
                        , recommendation = "x"
                        , why = "w"
                        , whyDoc = [ RichText.Heading 2 [ RichText.Text "w" ] ]
                        , details = [ { title = "T", body = "B", bodyDoc = [ RichText.Rule ], option = Nothing } ]
                        , status = Open
                        , answer = ""
                        , kind = ""
                        , follows = Nothing
                        }

                    board : Board.Board
                    board =
                        { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ { session = "s1", project = "p", cards = [ c ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] } ] }
                in
                Board.encode board
                    |> Expect.all
                        [ Encode.encode 0 >> String.contains "\"briefingDoc\":[{\"kind\":\"paragraph\"" >> Expect.equal True
                        , Encode.encode 0 >> String.contains "\"whyDoc\":[{\"kind\":\"heading\"" >> Expect.equal True
                        , Encode.encode 0 >> String.contains "\"bodyDoc\":[{\"kind\":\"rule\"}]" >> Expect.equal True
                        , Decode.decodeValue Board.decoder >> Expect.equal (Ok board)
                        ]
        , unitRoundTripSuite
        , test "round trips a detail's option" <|
            \_ ->
                let
                    board : Board.Board
                    board =
                        { notifications = Nothing
                        , reports = []
                        , schedulerOn = False
                        , schedulerRuns = []
                        , feed = []
                        , undo = Nothing
                        , seq = 1
                        , home = ""
                        , running = []
                        , prefixes = []
                        , units = []
                        , sessions =
                            [ { session = "s1"
                              , project = "p"
                              , cards =
                                    [ { id = "c1"
                                      , source = "a"
                                      , briefing = "b"
                                      , briefingDoc = RichText.fromText "b"
                                      , question = "Q"
                                      , options = [ "x", "y" ]
                                      , recommendation = "x"
                                      , why = "w"
                                      , whyDoc = RichText.fromText "w"
                                      , details =
                                            [ { title = "Why y", body = "Because.", bodyDoc = RichText.fromText "Because.", option = Just "y" }
                                            , { title = "Today", body = "As is.", bodyDoc = RichText.fromText "As is.", option = Nothing }
                                            ]
                                      , status = Open
                                      , answer = ""
                                      , kind = ""
                                      , follows = Nothing
                                      }
                                    ]
                              , waiting = Nothing
                              , firstPrompt = Nothing
                              , landing = False
                              , landNote = Nothing
                              , closable = False
                              , removed = False
                              , ended = False
                              , replacedBy = Nothing
                              , idleSince = Nothing
                              , name = Nothing
                              , lastPrompt = Nothing
                              , lastMessageDoc = []
                              , scheduledFor = Nothing
                              , messages = []
                              }
                            ]
                        }
                in
                Board.encode board
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok board)
        , test "writes a detail's option only when it has one" <|
            \_ ->
                Board.encode { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ { session = "s1", project = "p", cards = [ { id = "c1", source = "a", briefing = "b", briefingDoc = RichText.fromText "b", question = "Q", options = [ "x", "y" ], recommendation = "x", why = "w", whyDoc = RichText.fromText "w", details = [ { title = "T", body = "B", bodyDoc = RichText.fromText "B", option = Just "y" }, { title = "U", body = "C", bodyDoc = RichText.fromText "C", option = Nothing } ], status = Open, answer = "", kind = "", follows = Nothing } ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] } ] }
                    |> Encode.encode 0
                    |> Expect.all
                        [ String.contains "\"option\":\"y\"" >> Expect.equal True
                        , String.split "\"option\"" >> List.length >> Expect.equal 2
                        ]
        , test "writes no follows key for a card that follows none" <|
            \_ ->
                Board.encode { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ Fixtures.session [ Fixtures.card ] ] }
                    |> Encode.encode 0
                    |> String.contains "\"follows\""
                    |> Expect.equal False
        , test "round trips an empty board" <|
            \_ ->
                Board.encode { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 0, home = "", running = [], prefixes = [], units = [], sessions = [] }
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 0, home = "", running = [], prefixes = [], units = [], sessions = [] })
        , test "decodes the home folder" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":1,"home":"/home/ba","units":[],"sessions":[]}"""
                    |> Result.map .home
                    |> Expect.equal (Ok "/home/ba")
        , test "round trips the home folder" <|
            \_ ->
                Board.encode { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "/home/ba", running = [], prefixes = [], units = [], sessions = [] }
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "/home/ba", running = [], prefixes = [], units = [], sessions = [] })
        , test "decodes the prefixes of the known projects" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":1,"prefixes":["bl","sh"],"units":[],"sessions":[]}"""
                    |> Expect.equal (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [ "bl", "sh" ], units = [], sessions = [] })
        , test "a board saved before prefixes existed has none" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":1,"units":[],"sessions":[]}"""
                    |> Result.map .prefixes
                    |> Expect.equal (Ok [])
        , test "round trips the prefixes" <|
            \_ ->
                Board.encode { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [ "bl", "sh" ], units = [], sessions = [] }
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [ "bl", "sh" ], units = [], sessions = [] })
        ]


unitDecodeSuite : Test
unitDecodeSuite =
    describe "decodes a unit"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        Decode.decodeString Board.decoder ("""{"seq":2,"units":[{"unit":"dk-9","project":"docket","title":"Style guide","standing":"working","step":"review round 2" """ ++ row.fields ++ """}],"sessions":[]}""")
                            |> Expect.equal (Ok (boardOf row.want))
            )
            [ { name = "with only what every unit has, the rest empty and no progress", fields = "", want = bareUnit }
            , { name = "with its waitingOn, until and why", fields = ",\"waitingOn\":\"2026-12-18T14:30:00+01:00\",\"until\":\"14:30\",\"why\":\"usage pause\"", want = { bareUnit | waitingOn = "2026-12-18T14:30:00+01:00", until = "14:30", why = "usage pause" } }
            , { name = "that is stopped", fields = ",\"stopped\":true", want = { bareUnit | stopped = True } }
            , { name = "with its branch and land question", fields = ",\"branch\":\"dk-3-thing\",\"land\":\"Land dk-3 on main?\"", want = { bareUnit | branch = "dk-3-thing", land = "Land dk-3 on main?" } }
            , { name = "with its leftovers", fields = ",\"leftovers\":[\"dk-4-x not on main\"]", want = { bareUnit | leftovers = [ "dk-4-x not on main" ] } }
            , { name = "with its session and sessionName", fields = ",\"session\":\"s-1a2b3c4d5e\",\"sessionName\":\"Docket dispatch\"", want = { bareUnit | session = "s-1a2b3c4d5e", sessionName = "Docket dispatch" } }
            , { name = "with its progress", fields = ",\"progress\":{\"stories\":4,\"storiesDone\":2,\"lastStep\":\"dk-9.3\",\"started\":1798272000000,\"timedTo\":1798286400000,\"worked\":7800,\"waited\":1500,\"storyTimes\":[3000,4200]}", want = { bareUnit | progress = Just progress } }
            , { name = "with progress that has no last step", fields = ",\"progress\":{\"stories\":4,\"storiesDone\":2,\"started\":1798272000000,\"timedTo\":1798286400000,\"worked\":7800,\"waited\":1500,\"storyTimes\":[3000,4200]}", want = { bareUnit | progress = Just { progress | lastStep = "" } } }
            , { name = "with progress saved by the version before, which has no story times", fields = ",\"progress\":{\"stories\":4,\"storiesDone\":2,\"lastStep\":\"dk-9.3\",\"started\":1798272000000,\"timedTo\":1798286400000,\"worked\":7800,\"waited\":1500}", want = { bareUnit | progress = Just { progress | storyTimes = [] } } }
            ]
        )


unitRoundTripSuite : Test
unitRoundTripSuite =
    describe "is the inverse of Board.decoder for a unit"
        (List.map
            (\( name, unit ) ->
                test name <|
                    \_ ->
                        Board.encode (boardOf unit)
                            |> Decode.decodeValue Board.decoder
                            |> Expect.equal (Ok (boardOf unit))
            )
            [ ( "with only what every unit has", bareUnit )
            , ( "with a branch and land question", { bareUnit | standing = "done", branch = "dk-3-thing", land = "Land dk-3 on main?" } )
            , ( "with a session and its name", { bareUnit | session = "s-1a2b3c4d5e", sessionName = "Docket dispatch" } )
            , ( "with progress", { bareUnit | progress = Just progress } )
            , ( "with progress that has no last step", { bareUnit | progress = Just { progress | lastStep = "" } } )
            ]
        )


boardOf : Board.Unit -> Board.Board
boardOf unit =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [], units = [ unit ], sessions = [] }


bareUnit : Board.Unit
bareUnit =
    { unit = "dk-9"
    , project = "docket"
    , title = "Style guide"
    , standing = "working"
    , step = "review round 2"
    , waitingOn = ""
    , until = ""
    , why = ""
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = ""
    , sessionName = ""
    , progress = Nothing
    }


progress : Board.Progress
progress =
    { stories = 4, storiesDone = 2, lastStep = "dk-9.3", started = Time.millisToPosix 1798272000000, timedTo = Time.millisToPosix 1798286400000, worked = 7800, waited = 1500, storyTimes = [ 3000, 4200 ] }


messagesSuite : Test
messagesSuite =
    describe "a session's messages, and whether its running line takes one"
        [ test "are read from the reply" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":2,"sessions":[{"session":"s1","project":"p","cards":[],"messages":[{"batch":"b1","text":"one","change":"p1:1"},{"batch":"b2","text":"two\\nlines"}]}],"running":[
                    {"session":"s1","name":"","project":"docket","status":"idle","docket":"on","takesMessages":true}
                ]}"""
                    |> Result.map (\board -> ( List.map .takesMessages board.running, List.map .messages board.sessions ))
                    |> Expect.equal (Ok ( [ True ], [ [ { batch = "b1", text = "one", change = "p1:1" }, { batch = "b2", text = "two\nlines", change = "" } ] ] ))
        , test "are none in a board saved before them" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":2,"sessions":[{"session":"s1","project":"p","cards":[]}]}"""
                    |> Result.map (.sessions >> List.map .messages)
                    |> Expect.equal (Ok [ [] ])
        , describe "are kept by the encoding that is read back"
            (List.map
                (\( name, encode ) ->
                    test name <|
                        \_ ->
                            encode messagedBoard
                                |> Decode.decodeValue Board.decoder
                                |> Expect.equal (Ok messagedBoard)
                )
                [ ( "Board.encode", Board.encode )
                , ( "Board.encodeByRef", Board.encodeByRef )
                ]
            )
        , test "are written only where set" <|
            \_ ->
                Board.encode messagedBoard
                    |> Decode.decodeValue
                        (Decode.map2 Tuple.pair
                            (Decode.field "running" (Decode.list (Decode.maybe (Decode.field "takesMessages" Decode.bool))))
                            (Decode.field "sessions" (Decode.list (Decode.maybe (Decode.map (always True) (Decode.field "messages" Decode.value)))))
                        )
                    |> Expect.equal (Ok ( [ Just True, Nothing ], [ Just True, Nothing ] ))
        , test "are written with a change id only where they have one" <|
            \_ ->
                Board.encode messagedBoard
                    |> Decode.decodeValue
                        (Decode.field "sessions"
                            (Decode.index 0
                                (Decode.field "messages" (Decode.list (Decode.maybe (Decode.field "change" Decode.string))))
                            )
                        )
                    |> Expect.equal (Ok [ Just "p1:1", Nothing ])
        , describe "of a session are the changes reply's after a merge"
            (List.map
                (\( name, held, changed ) ->
                    test name <|
                        \_ ->
                            Board.merge (startedBoard [ changed ]) (startedBoard held)
                                |> .sessions
                                |> Expect.equal [ changed ]
                )
                [ ( "as a session new to the board", [], messaged )
                , ( "as a session the board holds that now has a message", [ started ], messaged )
                , ( "as a session the board holds whose last message went", [ messaged ], started )
                ]
            )
        ]


messaged : Board.Session
messaged =
    { started | messages = [ { batch = "b1", text = "one", change = "p1:1" }, { batch = "b2", text = "two", change = "" } ] }


messagedBoard : Board.Board
messagedBoard =
    let
        taking : Board.Running
        taking =
            Fixtures.running "s1"
    in
    { notifications = Nothing
    , reports = []
    , schedulerOn = False
    , schedulerRuns = []
    , feed = []
    , undo = Nothing
    , seq = 2
    , home = ""
    , running = [ { taking | takesMessages = True }, Fixtures.running "s2" ]
    , prefixes = []
    , units = []
    , sessions = [ messaged, { started | session = "s3" } ]
    }
