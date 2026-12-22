module ReportSizeTest exposing (suite)

import Board exposing (Status(..))
import Dict
import Expect
import Fixtures
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Layout
import Main
import Set
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText)


suite : Test
suite =
    describe "ReportSize"
        [ describe "cutHistory" (List.map cutRow cutRows)
        , test "encoding the model and decoding it again gives back every field encodeModel writes" <|
            \_ ->
                Main.encodeModel everyField
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map Main.encodeModel
                    |> Expect.equal (Ok (Main.encodeModel everyField))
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
        , test "a page's snapshot marks that it restores from its model, beside the model, messages and scroll" <|
            \_ ->
                Main.encodePage everyField { x = 3, y = 120 }
                    |> Expect.all
                        [ Decode.decodeValue (Decode.field "restoreFrom" Decode.string) >> Expect.equal (Ok "model")
                        , Decode.decodeValue (Decode.field "model" Decode.value) >> Expect.equal (Ok (Main.encodeModel everyField))
                        , Decode.decodeValue (Decode.field "messages" (Decode.list Decode.value)) >> Expect.equal (Ok (List.map Main.encodeMsg (Main.messages everyField)))
                        , Decode.decodeValue (Decode.field "scroll" Decode.value)
                            >> Expect.equal (Ok (Encode.object [ ( "x", Encode.float 3 ), ( "y", Encode.float 120 ) ]))
                        ]
        , test "a page's snapshot keeps a history of exactly 8 MiB whole" <|
            \_ ->
                snapshotLabels (historyOf eightMiB)
                    |> Expect.equal (Ok [ "board", "f1", "f2" ])
        , test "a page's snapshot cuts a history one byte over 8 MiB to the newest messages that fit" <|
            \_ ->
                snapshotLabels (historyOf (eightMiB + 1))
                    |> Expect.equal (Ok [ "f1", "f2" ])
        , test "a report marked restoreFrom model decodes with its model" <|
            \_ ->
                reportJson [ ( "restoreFrom", Encode.string "model" ), ( "model", Main.encodeModel everyField ) ]
                    |> Decode.decodeValue Main.reportDecoder
                    |> Result.map (\r -> ( Maybe.map Main.encodeModel r.model, r.messages ))
                    |> Expect.equal (Ok ( Just (Main.encodeModel everyField), [ Main.TypedChanged "c1" "kept" ] ))
        , test "a report without the marker decodes with no model and its messages, even when its model holds only the page" <|
            \_ ->
                reportJson [ ( "model", Encode.object [ ( "page", Encode.string "p1" ) ] ) ]
                    |> Decode.decodeValue Main.reportDecoder
                    |> Result.map (\r -> ( Maybe.map Main.encodeModel r.model, r.messages ))
                    |> Expect.equal (Ok ( Nothing, [ Main.TypedChanged "c1" "kept" ] ))
        , test "a report restored from its model files its next snapshot with the messages oldest first" <|
            \_ ->
                Main.update (Main.ReportLoaded (Ok { messages = [ Main.TypedChanged "c1" "a", Main.TypedChanged "c1" "ab" ], scroll = { x = 0, y = 0 }, model = Just Fixtures.fresh })) Fixtures.fresh
                    |> Tuple.first
                    |> (\restored -> Main.encodePage restored { x = 0, y = 0 })
                    |> Decode.decodeValue (Decode.field "messages" (Decode.list Main.msgDecoder))
                    |> Result.map (List.take 2)
                    |> Expect.equal (Ok [ Main.TypedChanged "c1" "a", Main.TypedChanged "c1" "ab" ])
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


eightMiB : Int
eightMiB =
    8388608


{-| An empty board, then two messages, whose compact JSON array is this many bytes.
-}
historyOf : Int -> List Main.Msg
historyOf total =
    let
        first =
            typedOf "f1" 4000000

        rest =
            total - size [ e1, first ] - 1
    in
    [ e1, first, typedOf "f2" rest ]


{-| The labels of the messages the page's snapshot carries when the model's history is these messages, short so a failure prints small.
-}
snapshotLabels : List Main.Msg -> Result Decode.Error (List String)
snapshotLabels history =
    Main.encodePage { everyField | history = List.reverse history } { x = 0, y = 0 }
        |> Decode.decodeValue (Decode.field "messages" (Decode.list Main.msgDecoder))
        |> Result.map (List.map labelOf)


labelOf : Main.Msg -> String
labelOf msg =
    case msg of
        Main.TypedChanged _ text ->
            String.left 2 text

        Main.BoardLoaded _ (Ok _) ->
            "board"

        _ ->
            "other"


reportJson : List ( String, Encode.Value ) -> Encode.Value
reportJson extra =
    Encode.object
        ([ ( "messages", Encode.list Main.encodeMsg [ Main.TypedChanged "c1" "kept" ] )
         , ( "scroll", Encode.object [ ( "x", Encode.float 0 ), ( "y", Encode.float 0 ) ] )
         ]
            ++ extra
        )


{-| A model with every field encodeModel writes set to a value other than its default.
-}
everyField : Main.Model
everyField =
    let
        base =
            Fixtures.fresh

        withBead =
            Main.update (Main.BeadOpened "bl-3.1" "/work/blog") base |> Tuple.first
    in
    { withBead
        | page = "page-9"
        , board = boardWith [ Open ]
        , layout = Layout.update (boardWith [ Open ]).sessions Layout.empty
        , typed = Dict.fromList [ ( "c1", "maybe 80" ) ]
        , open = Set.fromList [ ( "c1", "Today" ) ]
        , openUnits = Set.fromList [ ( "/work/shop", "dk-9" ) ]
        , foldedProjects = Set.fromList [ "shop" ]
        , optionDetails = Dict.fromList [ ( "c1", "8080" ) ]
        , focused = Just "c1"
        , typing = Just "c1"
        , scrollPending = True
        , keyList = True
        , beadTitles = Dict.fromList [ ( "sh-12", "Ship the cart" ) ]
        , beadHover = Just { id = "sh-12", anchor = { left = 110, bottom = 236 }, error = Just "sh-12 was not found" }
    }


{-| A board whose card links sh-12, with the pointer on that link and its title read.
-}
titledOnScreen : Main.Model
titledOnScreen =
    let
        card =
            Fixtures.card

        linking =
            { undo = Nothing
            , seq = 1
            , prefixes = [ "sh" ]
            , units = []
            , sessions = [ { session = "s1", project = "/work/shop", cards = [ { card | id = "c1", question = "Does sh-12 need the flag?" } ] } ]
            }

        bead =
            { id = "sh-12", title = "Ship the cart", status = "open", description = Nothing, design = Nothing, acceptanceCriteria = Nothing, notes = Nothing }
    in
    Fixtures.fresh
        |> (\m -> Main.update (Main.BoardLoaded Nothing (Ok linking)) m |> Tuple.first)
        |> (\m -> Main.update (Main.BeadHovered "sh-12" "/work/shop" { left = 110, bottom = 236 }) m |> Tuple.first)
        |> (\m -> Main.update (Main.BeadTitled "sh-12" (Ok bead)) m |> Tuple.first)


type alias Row =
    { name : String
    , budget : Int
    , history : List Main.Msg
    , want : List Main.Msg
    }


cutRow : Row -> Test
cutRow row =
    test row.name <|
        \_ -> Main.cutHistory row.budget row.history |> Expect.equal row.want


cutRows : List Row
cutRows =
    [ { name = "a history holding no empty board is kept whole"
      , budget = roomy
      , history = [ b1, t1 ]
      , want = [ b1, t1 ]
      }
    , { name = "the cut keeps the empty board itself and what follows"
      , budget = roomy
      , history = [ b1, e1, t1 ]
      , want = [ e1, t1 ]
      }
    , { name = "the cut is at the last empty board"
      , budget = roomy
      , history = [ e1, t1, b2, e2, t2 ]
      , want = [ e2, t2 ]
      }
    , { name = "a board with no sessions is empty"
      , budget = roomy
      , history = [ e1, t1, b2, bare, t2 ]
      , want = [ bare, t2 ]
      }
    , { name = "a board whose only cards are answered is not empty"
      , budget = roomy
      , history = [ e1, answeredBoard, t1 ]
      , want = [ e1, answeredBoard, t1 ]
      }
    , { name = "a board whose only card is parked is not empty"
      , budget = roomy
      , history = [ e1, parkedBoard, t1 ]
      , want = [ e1, parkedBoard, t1 ]
      }
    , { name = "a failed board load is not an empty board"
      , budget = roomy
      , history = [ b1, e1, failed, t1 ]
      , want = [ e1, failed, t1 ]
      }
    , { name = "the cut is at the last changes reply that leaves the board empty"
      , budget = roomy
      , history = [ e1, t1, goneChanges, noChanges, t2 ]
      , want = [ noChanges, t2 ]
      }
    , { name = "changes that send and withdraw the last cards empty the board"
      , budget = roomy
      , history = [ b1, t1, goneChanges, t2 ]
      , want = [ goneChanges, t2 ]
      }
    , { name = "changes that leave a card drawn do not empty the board"
      , budget = roomy
      , history = [ twoOpen, t1, firstSentChanges, t2 ]
      , want = [ twoOpen, t1, firstSentChanges, t2 ]
      }
    , { name = "changes carrying no cards keep the cards the board holds"
      , budget = roomy
      , history = [ b1, noChanges, t1 ]
      , want = [ b1, noChanges, t1 ]
      }
    , { name = "changes carrying an open card fill an empty board"
      , budget = roomy
      , history = [ e1, openChanges, t1 ]
      , want = [ e1, openChanges, t1 ]
      }
    , { name = "a stale changes reply does not empty the board"
      , budget = roomy
      , history = [ openAtSeq3, firstSentChanges, t1 ]
      , want = [ openAtSeq3, firstSentChanges, t1 ]
      }
    , { name = "a changes reply counts against the budget like any message"
      , budget = size [ goneChanges, t1 ] - 1
      , history = [ goneChanges, t1 ]
      , want = [ t1 ]
      }
    , { name = "an empty history stays empty"
      , budget = roomy
      , history = []
      , want = []
      }
    , { name = "over budget, the oldest messages go and the newest that fit stay"
      , budget = size [ t2, t3 ]
      , history = [ e1, t1, t2, t3 ]
      , want = [ t2, t3 ]
      }
    , { name = "a history totalling exactly the budget is kept whole"
      , budget = size [ e1, t1 ]
      , history = [ e1, t1 ]
      , want = [ e1, t1 ]
      }
    , { name = "a history one byte over the budget loses its oldest message"
      , budget = size [ e1, t1 ] - 1
      , history = [ e1, t1 ]
      , want = [ t1 ]
      }
    , { name = "a newest message over the budget leaves no messages"
      , budget = size [ t1 ] - 1
      , history = [ e1, t1 ]
      , want = []
      }
    , { name = "what is kept is the newest run, never an older message after a gap"
      , budget = size [ t1, t3 ]
      , history = [ e1, t1, t2, t3 ]
      , want = [ t3 ]
      }
    , { name = "the budget counts UTF-8 bytes, not characters"
      , budget = size [ e1, accented ] - 1
      , history = [ e1, accented ]
      , want = [ accented ]
      }
    ]


roomy : Int
roomy =
    100000


{-| The UTF-8 byte count of the messages as a compact JSON array.
-}
size : List Main.Msg -> Int
size messages =
    Encode.encode 0 (Encode.list Main.encodeMsg messages)
        |> String.foldl (\c n -> n + utf8Width (Char.toCode c)) 0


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


{-| A message of exactly this many bytes once encoded, marked by its label.
-}
typedOf : String -> Int -> Main.Msg
typedOf label bytes =
    let
        own =
            size [ Main.TypedChanged "c" label ] - 2
    in
    Main.TypedChanged "c" (label ++ String.repeat (bytes - own) "x")


t1 : Main.Msg
t1 =
    typedOf "t1" 120


t2 : Main.Msg
t2 =
    typedOf "t2" 130


t3 : Main.Msg
t3 =
    typedOf "t3" 140


accented : Main.Msg
accented =
    Main.TypedChanged "c" (String.repeat 50 "é")


boardWith : List Status -> Board.Board
boardWith statuses =
    { undo = Nothing
    , seq = 1
    , prefixes = []
    , units = []
    , sessions =
        [ Fixtures.session
            (List.indexedMap
                (\i status ->
                    let
                        card =
                            Fixtures.card
                    in
                    { card | id = "c" ++ String.fromInt (i + 1), status = status }
                )
                statuses
            )
        ]
    }


loaded : String -> Board.Board -> Main.Msg
loaded tag board =
    Main.BoardLoaded (Just tag) (Ok board)


b1 : Main.Msg
b1 =
    loaded "b1" (boardWith [ Open ])


b2 : Main.Msg
b2 =
    loaded "b2" (boardWith [ Sent, Open ])


e1 : Main.Msg
e1 =
    loaded "e1" (boardWith [ Sent, Withdrawn ])


e2 : Main.Msg
e2 =
    loaded "e2" (boardWith [ Sent ])


bare : Main.Msg
bare =
    loaded "bare" { undo = Nothing, seq = 2, prefixes = [], units = [], sessions = [] }


answeredBoard : Main.Msg
answeredBoard =
    loaded "answered" (boardWith [ Sent, Answered ])


parkedBoard : Main.Msg
parkedBoard =
    loaded "parked" (boardWith [ Later ])


goneChanges : Main.Msg
goneChanges =
    Main.BoardChanged (Just "gone") (boardWith [ Sent, Withdrawn ])


firstSentChanges : Main.Msg
firstSentChanges =
    Main.BoardChanged (Just "first-sent") (boardWith [ Sent ])


openChanges : Main.Msg
openChanges =
    Main.BoardChanged (Just "open") (boardWith [ Open ])


twoOpen : Main.Msg
twoOpen =
    loaded "two-open" (boardWith [ Open, Open ])


openAtSeq3 : Main.Msg
openAtSeq3 =
    let
        board =
            boardWith [ Open ]
    in
    loaded "seq3" { board | seq = 3 }


noChanges : Main.Msg
noChanges =
    Main.BoardChanged Nothing { undo = Nothing, seq = 2, prefixes = [], units = [], sessions = [] }


failed : Main.Msg
failed =
    Main.BoardLoaded Nothing (Err Http.NetworkError)
