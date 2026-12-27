module ReportSizeTest exposing (suite)

import BacklogTab
import Bead exposing (Bead)
import Board exposing (Status(..))
import Dict exposing (Dict)
import Expect
import Fixtures
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Layout
import Main
import RichText
import Set
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText)


suite : Test
suite =
    describe "ReportSize"
        [ referenceForm
        , restoredReferenceForm
        , test "a report on a full board with a long text fits a mobile upload, its typing one step" <|
            \_ ->
                referencePage fullBoardReport
                    |> Expect.all
                        [ Result.map utf8Length >> expectOk (Expect.atMost 131072)
                        , Result.andThen messageTypes >> Expect.equal (Ok [ "BoardLoaded", "BoardLoaded", "ReportOpened", "ReportTyped" ])
                        ]
        , test "encoding the model and decoding it again gives back every field encodeModel writes" <|
            \_ ->
                Main.encodeModel everyField
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (Main.encodeModel >> Encode.encode 0)
                    |> Expect.equal (Ok (Encode.encode 0 (Main.encodeModel everyField)))
        , test "encoding the model and decoding it again gives back its bead titles and the hovered link" <|
            \_ ->
                Main.encodeModel everyField
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (\m -> ( m.beadTitles, m.beadHover ))
                    |> Expect.equal (Ok ( everyField.beadTitles, everyField.beadHover ))
        , test "a report restored from its model shows the bead title that was on screen when it was filed" <|
            \_ ->
                Main.update (Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just titledOnScreen })) Fixtures.fresh
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ attribute (Html.Attributes.attribute "data-piece" "bead-title") ]
                    |> Query.has [ exactText "Ship the cart" ]
        , test "a model written before bead titles were carried decodes with none" <|
            \_ ->
                Main.encodeModel Fixtures.fresh
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (\m -> ( m.beadTitles, m.beadHover ))
                    |> Expect.equal (Ok ( Dict.empty, Nothing ))
        , test "a report restored from its stored page keeps each card's kind" <|
            \_ ->
                let
                    card : Board.Card
                    card =
                        Fixtures.card

                    filed : Encode.Value
                    filed =
                        Fixtures.filedPage { x = 0, y = 0 }
                            (applied [ Main.BoardLoaded (Just firstTag) (Ok (boardOf 1 [ { card | kind = "security" } ])) ])
                in
                Decode.decodeValue Main.reportDecoder filed
                    |> Result.map
                        (\report ->
                            let
                                opened : Main.Model
                                opened =
                                    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
                                        |> Tuple.first
                            in
                            (Main.update (Main.ReportLoaded (Ok report)) opened |> Tuple.first).board.sessions
                                |> List.concatMap .cards
                                |> List.map .kind
                        )
                    |> Expect.equal (Ok [ "security" ])
        , test "a page's snapshot marks that it restores from its model, beside the model, messages and scroll" <|
            \_ ->
                Fixtures.filedPage { x = 3, y = 120 } everyField
                    |> Expect.all
                        [ Decode.decodeValue (Decode.field "restoreFrom" Decode.string) >> Expect.equal (Ok "model")
                        , Decode.decodeValue (Decode.field "model" Decode.value) >> Result.map (Encode.encode 0) >> Expect.equal (Ok (Encode.encode 0 (Main.encodeModel everyField)))
                        , Decode.decodeValue (Decode.field "messages" (Decode.list (Decode.keyValuePairs Decode.string)))
                            >> Expect.equal (Ok [ [ ( "type", "BeadOpened" ) ], [ ( "type", "BacklogProjectToggled" ) ] ])
                        , Decode.decodeValue (Decode.field "scroll" Decode.value)
                            >> Result.map (Encode.encode 0)
                            >> Expect.equal (Ok """{"x":3,"y":120}""")
                        ]
        , test "a report marked restoreFrom model decodes with its model" <|
            \_ ->
                reportJson [ ( "restoreFrom", Encode.string "model" ), ( "model", Main.encodeModel everyField ) ]
                    |> Decode.decodeValue Main.reportDecoder
                    |> Result.map (\r -> ( Maybe.map (Main.encodeModel >> Encode.encode 0) r.model, r.messages ))
                    |> Expect.equal (Ok ( Just (Encode.encode 0 (Main.encodeModel everyField)), [ "TypedChanged" ] ))
        , test "a report without the marker decodes with no model and its messages, even when its model holds only the page" <|
            \_ ->
                reportJson [ ( "model", Encode.object [ ( "page", Encode.string "p1" ) ] ) ]
                    |> Decode.decodeValue Main.reportDecoder
                    |> Result.map (\r -> ( Maybe.map Main.encodeModel r.model, r.messages ))
                    |> Expect.equal (Ok ( Nothing, [ "TypedChanged" ] ))
        , test "a report marked restoreFrom model with a model that does not decode fails" <|
            \_ ->
                reportJson [ ( "restoreFrom", Encode.string "model" ), ( "model", Encode.object [ ( "page", Encode.int 3 ) ] ) ]
                    |> Decode.decodeValue Main.reportDecoder
                    |> Result.map (always ())
                    |> expectErr
        , test "a report whose restoreFrom marker is an unknown string fails, naming the value it got" <|
            \_ ->
                reportJson [ ( "restoreFrom", Encode.string "snapshot" ) ]
                    |> Decode.decodeValue Main.reportDecoder
                    |> Result.map (always ())
                    |> Result.mapError Decode.errorToString
                    |> expectErrContaining "snapshot"
        , test "a report whose restoreFrom marker is not a string fails" <|
            \_ ->
                reportJson [ ( "restoreFrom", Encode.int 7 ) ]
                    |> Decode.decodeValue Main.reportDecoder
                    |> Result.map (always ())
                    |> expectErr
        , test "a report whose restoreFrom marker is an unknown string fails at the field, without the rest of the report in the message" <|
            \_ ->
                reportJson [ ( "restoreFrom", Encode.string "x" ), ( "model", Main.encodeModel secretModel ) ]
                    |> Decode.decodeValue Main.reportDecoder
                    |> Result.map (always ())
                    |> Result.mapError Decode.errorToString
                    |> expectErrAtRestoreFrom
        , test "a report whose restoreFrom marker is not a string fails at the field, without the rest of the report in the message" <|
            \_ ->
                reportJson [ ( "restoreFrom", Encode.int 7 ), ( "model", Main.encodeModel secretModel ) ]
                    |> Decode.decodeValue Main.reportDecoder
                    |> Result.map (always ())
                    |> Result.mapError Decode.errorToString
                    |> expectErrAtRestoreFrom
        , test "reportResult for a marked report whose model fails to decode names the model and leaves its values out" <|
            \_ ->
                reportBody [ ( "restoreFrom", Encode.string "model" ), ( "model", Encode.object [ ( "page", Encode.string "p1" ), ( "file", Encode.object [ ( "text", Encode.string "SECRET-FILE" ) ] ) ] ) ]
                    |> reportResultError
                    |> expectMessage [ "Report r1 is not valid", "model" ] [ "SECRET-FILE" ]
        , test "reportResult for a report whose restoreFrom marker is unknown names restoreFrom and leaves the model out" <|
            \_ ->
                reportBody [ ( "restoreFrom", Encode.string "x" ), ( "model", Main.encodeModel secretModel ) ]
                    |> reportResultError
                    |> expectMessage [ "Report r1 is not valid", "restoreFrom" ] [ "SECRET-TYPED-TEXT" ]
        , test "reportResult for a marked report whose model is not an object leaves its value out" <|
            \_ ->
                reportBody [ ( "restoreFrom", Encode.string "model" ), ( "model", Encode.string "SECRET-STRING" ) ]
                    |> reportResultError
                    |> expectMessage [ "Report r1 is not valid" ] [ "SECRET-STRING" ]
        , test "reportResult for a report that does not decode names each way it failed, with the whole text of the error" <|
            \_ ->
                reportBody [ ( "restoreFrom", Encode.string "model" ), ( "model", modelWithBrokenCard ) ]
                    |> reportResultError
                    |> Result.map (always ())
                    |> Expect.equal (Err "Report r1 is not valid: .model.board.sessions[0].cards[0]: Expecting an OBJECT with a field named `briefing`; : Expecting an OBJECT with a field named `blocks`")
        ]


reportBody : List ( String, Encode.Value ) -> String
reportBody extra =
    Encode.encode 0 (reportJson extra)


reportResultError : String -> Result String Main.Report
reportResultError body =
    Main.reportResult "r1" (Http.GoodStatus_ { url = "/api/reports/r1", statusCode = 200, statusText = "OK", headers = Dict.empty } body)


expectMessage : List String -> List String -> Result String Main.Report -> Expect.Expectation
expectMessage present absent result =
    case result of
        Err message ->
            Expect.all
                (List.map (\f m -> Expect.equal True (String.contains f m) |> Expect.onFail ("expected the error to contain " ++ f ++ ", got: " ++ m)) present
                    ++ List.map (\f m -> Expect.equal False (String.contains f m) |> Expect.onFail ("expected the error not to contain " ++ f ++ ", got: " ++ m)) absent
                )
                message

        Ok _ ->
            Expect.fail "expected the report to be rejected, but it decoded"


secretModel : Main.Model
secretModel =
    { everyField | typed = Dict.fromList [ ( "c1", "SECRET-TYPED-TEXT" ) ] }


expectErrAtRestoreFrom : Result String () -> Expect.Expectation
expectErrAtRestoreFrom result =
    case result of
        Err message ->
            Expect.all
                [ \m -> Expect.equal False (String.contains "SECRET-TYPED-TEXT" m) |> Expect.onFail ("expected the error not to hold the report's model, got: " ++ m)
                , \m -> Expect.equal True (String.contains "json.restoreFrom" m) |> Expect.onFail ("expected the error to name json.restoreFrom, got: " ++ m)
                ]
                message

        Ok () ->
            Expect.fail "expected the report to fail to decode, but it decoded"


expectErr : Result a () -> Expect.Expectation
expectErr result =
    case result of
        Err _ ->
            Expect.pass

        Ok () ->
            Expect.fail "expected the report to fail to decode, but it decoded"


expectErrContaining : String -> Result String () -> Expect.Expectation
expectErrContaining fragment result =
    case result of
        Err message ->
            Expect.equal True (String.contains fragment message)
                |> Expect.onFail ("expected the error to contain " ++ fragment ++ ", got: " ++ message)

        Ok () ->
            Expect.fail "expected the report to fail to decode, but it decoded"


{-| A saved model whose one card holds its id alone.
-}
modelWithBrokenCard : Encode.Value
modelWithBrokenCard =
    let
        broken : Encode.Value
        broken =
            Encode.object
                [ ( "seq", Encode.int 1 )
                , ( "sessions"
                  , Encode.list identity
                        [ Encode.object
                            [ ( "session", Encode.string "s1" )
                            , ( "project", Encode.string "p" )
                            , ( "cards", Encode.list identity [ Encode.object [ ( "id", Encode.string "c1" ) ] ] )
                            ]
                        ]
                  )
                ]
    in
    Main.encodeModel Fixtures.fresh
        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
        |> Result.withDefault []
        |> List.map
            (\( key, value ) ->
                if key == "board" then
                    ( key, broken )

                else
                    ( key, value )
            )
        |> Encode.object


reportJson : List ( String, Encode.Value ) -> Encode.Value
reportJson extra =
    Encode.object
        ([ ( "messages", Encode.list identity [ Encode.object [ ( "type", Encode.string "TypedChanged" ), ( "card", Encode.string "c1" ), ( "text", Encode.string "kept" ) ] ] )
         , ( "scroll", Encode.object [ ( "x", Encode.float 0 ), ( "y", Encode.float 0 ) ] )
         ]
            ++ extra
        )


{-| A model with every field encodeModel writes set to a value other than its default.
-}
everyField : Main.Model
everyField =
    let
        base : Main.Model
        base =
            Fixtures.fresh

        withBead : Main.Model
        withBead =
            Main.update (Main.BeadOpened "bl-3.1" "/work/blog") base |> Tuple.first

        withBacklogFold : Main.Model
        withBacklogFold =
            Main.update (Main.BacklogTabMsg (BacklogTab.BacklogProjectToggled "/work/shop")) withBead |> Tuple.first
    in
    { withBacklogFold
        | page = "page-9"
        , board = boardWith [ Open ]
        , layout = Layout.update (boardWith [ Open ]).sessions Layout.empty
        , typed = Dict.fromList [ ( "c1", "maybe 80" ) ]
        , open = Set.singleton ( "c1", "Today" )
        , openUnits = Set.singleton ( "/work/shop", "dk-9" )
        , foldedProjects = Set.singleton "shop"
        , optionDetails = Dict.fromList [ ( "c1", "8080" ) ]
        , focused = Just "c1"
        , typing = Just "c1"
        , scrollPending = True
        , keyList = True
        , reportList = True
        , beadTitles = Dict.fromList [ ( "sh-12", "Ship the cart" ) ]
        , beadHover = Just { id = "sh-12", anchor = { left = 110, bottom = 236 }, error = Just "sh-12 was not found" }
    }


{-| A board whose card links sh-12, with the pointer on that link and its title read.
-}
titledOnScreen : Main.Model
titledOnScreen =
    let
        card : Board.Card
        card =
            Fixtures.card

        linking : Board.Board
        linking =
            { notifications = Nothing
            , reports = []
            , schedulerOn = False
            , schedulerRuns = []
            , feed = []
            , undo = Nothing
            , seq = 1
            , home = ""
            , running = []
            , prefixes = [ "sh" ]
            , units = []
            , sessions = [ { session = "s1", project = "/work/shop", cards = [ { card | id = "c1", question = "Does sh-12 need the flag?" } ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] } ]
            }

        bead : Bead
        bead =
            { id = "sh-12", title = "Ship the cart", status = "open", description = Nothing, design = Nothing, acceptanceCriteria = Nothing, notes = Nothing, labels = [] }
    in
    Fixtures.fresh
        |> (\m -> Main.update (Main.BoardLoaded Nothing (Ok linking)) m |> Tuple.first)
        |> (\m -> Main.update (Main.BeadHovered "sh-12" "/work/shop" { left = 110, bottom = 236 }) m |> Tuple.first)
        |> (\m -> Main.update (Main.BeadTitled "sh-12" (Ok bead)) m |> Tuple.first)


boardWith : List Status -> Board.Board
boardWith statuses =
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
        [ Fixtures.session
            (List.indexedMap
                (\i status ->
                    let
                        card : Board.Card
                        card =
                            Fixtures.card
                    in
                    { card | id = "c" ++ String.fromInt (i + 1), status = status }
                )
                statuses
            )
        ]
    }


{-| The page part an upload sends, its cards named by reference. The record
filing stores holds it as refPage, beside the whole page.
-}
referenceForm : Test
referenceForm =
    describe "the reference form of a report's page"
        [ describe "names a card of a board with an ETag by id and status, with its answer while docket may not hold it"
            (List.map referenceRow
                [ { name = "an open card, with its blank answer", status = Open, answer = "", quoted = Nothing, want = reference "c1" "open" (Just "") }
                , { name = "a parked card, with its answer", status = Later, answer = "maybe", quoted = Nothing, want = reference "c1" "later" (Just "maybe") }
                , { name = "an answered card, with the page's answer", status = Answered, answer = "8080", quoted = Nothing, want = reference "c1" "answered" (Just "8080") }
                , { name = "a sent card, without its answer", status = Sent, answer = "db1", quoted = Nothing, want = reference "c1" "sent" Nothing }
                , { name = "a withdrawn card, without its answer", status = Withdrawn, answer = "", quoted = Nothing, want = reference "c1" "withdrawn" Nothing }
                , { name = "an open card quoting an unanswered one, with the quote's blank answer", status = Open, answer = "", quoted = Just "", want = reference "c1" "open" (Just "") |> followsAnswer "" }
                , { name = "a sent card quoting an answer, with the quote's answer", status = Sent, answer = "db1", quoted = Just "localhost", want = reference "c1" "sent" Nothing |> followsAnswer "localhost" }
                , { name = "a withdrawn card quoting an answer, with the quote's answer", status = Withdrawn, answer = "", quoted = Just "localhost", want = reference "c1" "withdrawn" Nothing |> followsAnswer "localhost" }
                ]
            )
        , test "replaces the cards of the model's board, adds the model's boardTag and leaves the rest as the whole form has it" <|
            \_ ->
                forms taggedReport
                    |> Result.map
                        (\f ->
                            ( f.reference
                            , f.whole
                                |> setAt [ "model", "boardTag" ] (JString secondTag)
                                |> setAt [ "model", "board", "sessions", "0", "cards" ] (JArray [ reference "c1" "open" (Just ""), reference "c2" "sent" Nothing, reference "c3" "answered" (Just "8080") ])
                            )
                        )
                    |> expectSame
        , test "is the whole form when no board has an ETag" <|
            \_ ->
                forms (applied [ Main.BoardLoaded Nothing (Ok loadedBoard), Main.ReportOpened, Main.ReportTyped "see c2" ])
                    |> Result.map (\f -> ( f.reference, f.whole ))
                    |> expectSame
        , test "leaves no boardTag in the whole form" <|
            \_ ->
                wholePage taggedReport
                    |> Result.map (memberAt [ "model", "boardTag" ])
                    |> Expect.equal (Ok False)
        ]


{-| A page restored from a report may be on a docket with another log, so its
cards were not served with the ETag a later reply brings.
-}
restoredReferenceForm : Test
restoredReferenceForm =
    describe "the reference form of a page restored from a report"
        (List.map restoredRow
            [ { name = "a page restored from the model keeps its cards whole once changes are merged into them"
              , report = modelReport
              , reply = Main.BoardChanged (Just secondTag) (boardOf 2 [ cardOf "c4" Open "" ])
              , modelForm = identity
              }
            , { name = "a restored page keeps its cards whole after a whole board it does not draw"
              , report = modelReport
              , reply = Main.BoardLoaded (Just secondTag) (Ok (boardOf 1 [ cardOf "c1" Open "" ]))
              , modelForm = identity
              }
            , { name = "a restored page names its cards by reference once a whole board replaces them"
              , report = modelReport
              , reply = Main.BoardLoaded (Just secondTag) (Ok (boardOf 2 [ cardOf "c1" Open "" ]))
              , modelForm =
                    setAt [ "model", "boardTag" ] (JString secondTag)
                        >> setAt [ "model", "board", "sessions", "0", "cards" ] (JArray [ reference "c1" "open" (Just "") ])
              }
            ]
        )


type alias RestoredRow =
    { name : String
    , report : Result String Main.Report
    , reply : Main.Msg
    , modelForm : Json -> Json
    }


restoredRow : RestoredRow -> Test
restoredRow row =
    test row.name <|
        \_ ->
            let
                restored : Main.Model
                restored =
                    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
                        |> Tuple.first

                filing : Main.Model
                filing =
                    List.foldl (\msg model -> Main.update msg model |> Tuple.first)
                        restored
                        [ Main.ReportLoaded row.report, row.reply, Main.ReportOpened, Main.ReportTyped "see c1" ]
            in
            forms filing
                |> Result.map (\f -> ( f.reference, row.modelForm f.whole ))
                |> expectSame


{-| A report that carries its model, taken on a board served without an ETag.
-}
modelReport : Result String Main.Report
modelReport =
    Fixtures.filedPage { x = 0, y = 0 } (applied [ Main.BoardLoaded Nothing (Ok loadedBoard) ])
        |> Decode.decodeValue Main.reportDecoder
        |> Result.mapError Decode.errorToString


type alias ReferenceRow =
    { name : String
    , status : Status
    , answer : String
    , quoted : Maybe String
    , want : Json
    }


referenceRow : ReferenceRow -> Test
referenceRow row =
    test row.name <|
        \_ ->
            let
                card : Board.Card
                card =
                    Fixtures.card

                follows : Maybe Board.Quote
                follows =
                    Maybe.map (\answer -> { card = "c9", question = "Which host?", answer = answer }) row.quoted
            in
            forms (applied [ Main.BoardLoaded (Just firstTag) (Ok (boardOf 1 [ { card | status = row.status, answer = row.answer, follows = follows } ])), Main.ReportOpened, Main.ReportTyped "see c1" ])
                |> Result.map (.reference >> getAt [ "model", "board", "sessions", "0", "cards" ])
                |> Expect.equal (Ok (Just (JArray [ row.want ])))


firstTag : String
firstTag =
    "\"0000000aaaaaaaaa\""


secondTag : String
secondTag =
    "\"0000000bbbbbbbbb\""


boardOf : Int -> List Board.Card -> Board.Board
boardOf seq cards =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = [ Fixtures.session cards ] }


cardOf : String -> Status -> String -> Board.Card
cardOf id status answer =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | id = id, status = status, answer = answer }


loadedBoard : Board.Board
loadedBoard =
    boardOf 1 [ cardOf "c1" Open "", cardOf "c2" Answered "db1", cardOf "c3" Answered "8080" ]


changedBoard : Board.Board
changedBoard =
    boardOf 2 [ cardOf "c2" Sent "db1" ]


applied : List Main.Msg -> Main.Model
applied msgs =
    List.foldl (\msg model -> Main.update msg model |> Tuple.first) Fixtures.fresh msgs


taggedReport : Main.Model
taggedReport =
    applied
        [ Main.BoardLoaded (Just firstTag) (Ok loadedBoard)
        , Main.BoardChanged (Just secondTag) changedBoard
        , Main.ReportOpened
        , Main.ReportTyped "see c"
        , Main.ReportTyped "see c2"
        ]


longText : String
longText =
    String.left 2000 (String.repeat 167 "slow on bus ")


{-| A board of 24 sessions and 537 cards, loaded twice, and a report text typed
one key at a time.
-}
fullBoardReport : Main.Model
fullBoardReport =
    let
        text : String
        text =
            String.repeat 5000 "b"

        card : Int -> Board.Card
        card n =
            let
                base : Board.Card
                base =
                    if n <= 4 then
                        cardOf ("c" ++ String.fromInt n) Open ""

                    else if n == 5 then
                        cardOf "c5" Answered (String.repeat 7040 "a")

                    else if n <= 26 then
                        cardOf ("c" ++ String.fromInt n) Withdrawn ""

                    else
                        cardOf ("c" ++ String.fromInt n) Sent "db1"
            in
            { base | briefing = text, briefingDoc = RichText.fromText text }

        session : Int -> Board.Session
        session s =
            { session = "session-" ++ String.fromInt s
            , project = "/work/p" ++ String.fromInt (modBy 4 s)
            , cards = List.range 1 537 |> List.filter (\n -> modBy 24 n == s) |> List.map card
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

        board : Board.Board
        board =
            { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = List.map session (List.range 0 23) }
    in
    applied
        ([ Main.BoardLoaded (Just firstTag) (Ok board)
         , Main.BoardLoaded (Just firstTag) (Ok board)
         , Main.ReportOpened
         ]
            ++ List.map (\n -> Main.ReportTyped (String.left n longText)) (List.range 1 2000)
        )


{-| A field of the record that filing what the box holds would store.
-}
storedField : String -> Main.Model -> Result String String
storedField field model =
    case Main.reportStoreFor model (Main.ReportScrolled { x = 0, y = 0 }) of
        put :: _ ->
            Decode.decodeValue (Decode.at [ "put", field ] Decode.string) put
                |> Result.mapError (\_ -> "the report's record holds no " ++ field)

        [] ->
            Err "nothing was stored"


referencePage : Main.Model -> Result String String
referencePage =
    storedField "refPage"


wholePage : Main.Model -> Result String Json
wholePage =
    storedField "page" >> Result.andThen parsed


forms : Main.Model -> Result String { reference : Json, whole : Json }
forms model =
    Result.map2 (\reference_ whole -> { reference = reference_, whole = whole })
        (referencePage model |> Result.andThen parsed)
        (wholePage model)


messageTypes : String -> Result String (List String)
messageTypes =
    Decode.decodeString (Decode.field "messages" (Decode.list (Decode.field "type" Decode.string)))
        >> Result.mapError (\_ -> "the page's messages cannot be read")


utf8Width : Int -> Int
utf8Width code =
    if code < 0x80 then
        1

    else if code < 0x0800 then
        2

    else if code < 0x00010000 then
        3

    else
        4


utf8Length : String -> Int
utf8Length =
    String.foldl (\c n -> n + utf8Width (Char.toCode c)) 0


expectOk : (a -> Expect.Expectation) -> Result String a -> Expect.Expectation
expectOk expectation result =
    case result of
        Ok value ->
            expectation value

        Err message ->
            Expect.fail message


expectSame : Result String ( Json, Json ) -> Expect.Expectation
expectSame =
    expectOk (\( got, want ) -> got |> Expect.equal want)


{-| JSON as a value that compares whole: Encode.Value equality passes over a
key only one side holds.
-}
type Json
    = JNull
    | JBool Bool
    | JNumber Float
    | JString String
    | JArray (List Json)
    | JObject (Dict String Json)


jsonDecoder : Decode.Decoder Json
jsonDecoder =
    Decode.oneOf
        [ Decode.null JNull
        , Decode.map JBool Decode.bool
        , Decode.map JNumber Decode.float
        , Decode.map JString Decode.string
        , Decode.map JArray (Decode.list (Decode.lazy (\_ -> jsonDecoder)))
        , Decode.map JObject (Decode.dict (Decode.lazy (\_ -> jsonDecoder)))
        ]


parsed : String -> Result String Json
parsed =
    Decode.decodeString jsonDecoder >> Result.mapError Decode.errorToString


reference : String -> String -> Maybe String -> Json
reference id status answer =
    JObject
        (Dict.fromList
            ([ ( "cardRef", JString id ), ( "status", JString status ) ]
                ++ (answer |> Maybe.map (\a -> [ ( "answer", JString a ) ]) |> Maybe.withDefault [])
            )
        )


{-| The reference of a card with a quote, which holds the quote's answer alone.
-}
followsAnswer : String -> Json -> Json
followsAnswer answer =
    setAt [ "follows" ] (JObject (Dict.singleton "answer" (JString answer)))


getAt : List String -> Json -> Maybe Json
getAt path json =
    List.foldl (\key found -> Maybe.andThen (childAt key) found) (Just json) path


{-| The member of an object, or the item of an array, under this key or index.
-}
childAt : String -> Json -> Maybe Json
childAt key json =
    case json of
        JObject fields ->
            Dict.get key fields

        JArray items ->
            String.toInt key
                |> Maybe.andThen (\i -> List.head (List.drop i items))

        _ ->
            Nothing


memberAt : List String -> Json -> Bool
memberAt path json =
    getAt path json /= Nothing


{-| The JSON with the value at this path of keys and indexes replaced, or added
to its object.
-}
setAt : List String -> Json -> Json -> Json
setAt path new json =
    let
        down : String -> ( Json, List ( String, Json ) ) -> ( Json, List ( String, Json ) )
        down key ( parent, above ) =
            ( childAt key parent |> Maybe.withDefault JNull, ( key, parent ) :: above )
    in
    List.foldl down ( json, [] ) path
        |> Tuple.second
        |> List.foldl (\( key, parent ) child -> putChild key child parent) new


{-| The parent with this child as its member or item under this key or index. An
array without that index, and a value that is neither object nor array, stay as
they are.
-}
putChild : String -> Json -> Json -> Json
putChild key child parent =
    case parent of
        JObject fields ->
            JObject (Dict.insert key child fields)

        JArray items ->
            JArray
                (List.indexedMap
                    (\i item ->
                        if String.fromInt i == key then
                            child

                        else
                            item
                    )
                    items
                )

        _ ->
            parent
