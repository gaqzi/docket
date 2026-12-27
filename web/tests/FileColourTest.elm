module FileColourTest exposing (suite)

import Api
import Board
import Dict
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Piece exposing (FileContent(..))
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, id, tag)


suite : Test
suite =
    describe "a file read with its code coloured"
        [ replies
        , panelSuite
        , scrolling
        , reports
        ]


replies : Test
replies =
    describe "Api.fileResult"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        Api.fileResult (Http.GoodStatus_ metadata row.body)
                            |> Expect.equal (Ok row.expected)
            )
            [ { name = "a text reply with tokens is the text cut by their lengths"
              , body = """{"path":"web/cart.go","kind":"text","text":"package cart\\n","tokens":[["kn",7],["",6]]}"""
              , expected = FileColoured "package cart\n" [ { class = "kn", text = "package" }, { class = "", text = " cart\n" } ]
              }
            , { name = "the lengths count UTF-16 units, two for an emoji, and CR and LF one each"
              , body = """{"path":"web/cart.go","kind":"text","text":"// é🛒\\r\\nx\\r\\n","tokens":[["c1",6],["w",2],["nx",1],["w",2]]}"""
              , expected =
                    FileColoured "// é🛒\u{000D}\nx\u{000D}\n"
                        [ { class = "c1", text = "// é🛒" }
                        , { class = "w", text = "\u{000D}\n" }
                        , { class = "nx", text = "x" }
                        , { class = "w", text = "\u{000D}\n" }
                        ]
              }
            , { name = "a text reply with an empty list of tokens is the plain text"
              , body = """{"path":"web/cart.go","kind":"text","text":"package cart\\n","tokens":[]}"""
              , expected = FileShown "package cart\n"
              }
            , { name = "lengths that fall short of the text give the plain text"
              , body = """{"path":"web/cart.go","kind":"text","text":"package cart\\n","tokens":[["kn",7],["",5]]}"""
              , expected = FileShown "package cart\n"
              }
            , { name = "lengths that run past the text give the plain text"
              , body = """{"path":"web/cart.go","kind":"text","text":"package cart\\n","tokens":[["kn",7],["",7]]}"""
              , expected = FileShown "package cart\n"
              }
            , { name = "a negative length gives the plain text, even where the lengths add up"
              , body = """{"path":"web/cart.go","kind":"text","text":"package cart\\n","tokens":[["kn",14],["",-1]]}"""
              , expected = FileShown "package cart\n"
              }
            ]
        )


type Run
    = Bare String
    | Coloured String String


panelSuite : Test
panelSuite =
    describe "Piece.filePanel with a coloured file"
        [ test "the text block is marked as coloured" <|
            \_ ->
                panel Nothing (FileColoured source sourceTokens)
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "shown") ]
                        , Query.find [ part "text" ] >> Query.has [ class "file-text-coloured" ]
                        ]
        , test "the text block of a plain file is not marked as coloured" <|
            \_ ->
                panel Nothing (FileShown source)
                    |> Query.find [ part "text" ]
                    |> Query.hasNot [ class "file-text-coloured" ]
        , describe "each line holds its part of the tokens, and the lines together the file's text"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            panel Nothing (FileColoured row.text row.tokens)
                                |> Query.findAll [ part "line" ]
                                |> holdsLines row.lines
                )
                [ { name = "a final break, a blank line and a block comment over two lines"
                  , text = source
                  , tokens = sourceTokens
                  , lines =
                        [ [ Coloured "kn" "package", Bare " ", Coloured "nx" "cart", Bare "\n" ]
                        , [ Bare "\n" ]
                        , [ Coloured "cm" "/* kept\n" ]
                        , [ Coloured "cm" "a day */", Bare "\n" ]
                        ]
                  }
                , { name = "no final break and a raw string with a blank line in it"
                  , text = "x := `a\n\nb`"
                  , tokens =
                        [ { class = "nx", text = "x" }
                        , { class = "", text = " " }
                        , { class = "o", text = ":=" }
                        , { class = "", text = " " }
                        , { class = "s", text = "`a\n\nb`" }
                        ]
                  , lines =
                        [ [ Coloured "nx" "x", Bare " ", Coloured "o" ":=", Bare " ", Coloured "s" "`a\n" ]
                        , [ Coloured "s" "\n" ]
                        , [ Coloured "s" "b`" ]
                        ]
                  }
                , { name = "a last token that ends with the final break starts no further line"
                  , text = "// a\n"
                  , tokens = [ { class = "c1", text = "// a\n" } ]
                  , lines = [ [ Coloured "c1" "// a\n" ] ]
                  }
                , { name = "CRLF endings, with the CR ending a token or apart from its LF"
                  , text = crlfText
                  , tokens = crlfTokens
                  , lines =
                        [ [ Coloured "c1" "// a\u{000D}", Bare "\n" ]
                        , [ Coloured "nx" "x", Bare " ", Coloured "o" ":=", Bare " ", Coloured "mi" "1", Bare "\u{000D}", Bare "\n" ]
                        , [ Bare "\u{000D}\n" ]
                        , [ Coloured "cm" "/* b\u{000D}\n" ]
                        , [ Coloured "cm" "c */", Bare "\u{000D}\n" ]
                        ]
                  }
                ]
            )
        , test "the lines are numbered and named as a plain file's are" <|
            \_ ->
                panel Nothing (FileColoured source sourceTokens)
                    |> Query.findAll [ part "line" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ lineNo 1, id "file-line-1" ]
                        , Query.index 1 >> Query.has [ lineNo 2, id "file-line-2" ]
                        , Query.index 2 >> Query.has [ lineNo 3, id "file-line-3" ]
                        , Query.index 3 >> Query.has [ lineNo 4, id "file-line-4" ]
                        ]
        , test "the asked line alone is marked" <|
            \_ ->
                panel (Just 3) (FileColoured source sourceTokens)
                    |> Query.findAll [ attribute (Html.Attributes.attribute "data-marked" "true") ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ lineNo 3 ]
                        ]
        ]


scrolling : Test
scrolling =
    describe "Main.fileLineScroll with a coloured file"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        Main.fileLineScroll "s1"
                            "web/cart.go"
                            (Ok (FileColoured source sourceTokens))
                            (Just { session = "s1", path = "web/cart.go", content = FileLoading, line = Just row.line })
                            |> Expect.equal row.expected
            )
            [ { name = "the last line of the file is scrolled to", line = 4, expected = Just ( "file-panel", "file-line-4" ) }
            , { name = "a line past the last scrolls nowhere", line = 5, expected = Nothing }
            ]
        )


reports : Test
reports =
    describe "a coloured file in a report"
        [ test "the model is encoded as with the file plain" <|
            \_ ->
                Main.encodeModel (loaded (FileColoured source sourceTokens))
                    |> Encode.encode 0
                    |> Expect.equal (Encode.encode 0 (Main.encodeModel (loaded (FileShown source))))
        , test "the recorded arrival is encoded as a plain file's is" <|
            \_ ->
                Main.encodeMsg (arrival (FileColoured source sourceTokens))
                    |> Encode.encode 0
                    |> Expect.equal (Encode.encode 0 (Main.encodeMsg (arrival (FileShown source))))
        , test "a model decoded from the report shows the file plain with the same text" <|
            \_ ->
                Main.encodeModel (loaded (FileColoured source sourceTokens))
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map
                        (Main.view
                            >> Query.fromHtml
                            >> Query.find [ part "text" ]
                            >> Expect.all
                                [ Query.hasNot [ class "file-text-coloured" ]
                                , Query.findAll [ part "line" ]
                                    >> holdsLines
                                        [ [ Bare "package cart\n" ]
                                        , [ Bare "\n" ]
                                        , [ Bare "/* kept\n" ]
                                        , [ Bare "a day */\n" ]
                                        ]
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "with the Backlog tab shown over the open file, the model is encoded as with the file plain and keeps its panel" <|
            \_ ->
                let
                    onBacklog : FileContent -> Encode.Value
                    onBacklog content =
                        Main.encodeModel (loaded content |> update (Main.TabOpened "backlog"))
                in
                onBacklog (FileColoured source sourceTokens)
                    |> Expect.all
                        [ Encode.encode 0
                            >> Expect.equal (Encode.encode 0 (onBacklog (FileShown source)))
                        , Decode.decodeValue Main.modelDecoder
                            >> Result.map (Main.view >> Query.fromHtml >> Query.has [ part "text" ])
                            >> Result.withDefault (Expect.fail "the model did not decode")
                        ]
        ]


source : String
source =
    "package cart\n\n/* kept\na day */\n"


sourceTokens : List RichText.Token
sourceTokens =
    [ { class = "kn", text = "package" }
    , { class = "", text = " " }
    , { class = "nx", text = "cart" }
    , { class = "", text = "\n\n" }
    , { class = "cm", text = "/* kept\na day */" }
    , { class = "", text = "\n" }
    ]


crlfText : String
crlfText =
    "// a\u{000D}\nx := 1\u{000D}\n\u{000D}\n/* b\u{000D}\nc */\u{000D}\n"


crlfTokens : List RichText.Token
crlfTokens =
    [ { class = "c1", text = "// a\u{000D}" }
    , { class = "", text = "\n" }
    , { class = "nx", text = "x" }
    , { class = "", text = " " }
    , { class = "o", text = ":=" }
    , { class = "", text = " " }
    , { class = "mi", text = "1" }
    , { class = "", text = "\u{000D}" }
    , { class = "", text = "\n\u{000D}\n" }
    , { class = "cm", text = "/* b\u{000D}\nc */" }
    , { class = "", text = "\u{000D}\n" }
    ]


{-| The lines are these, in order, each made of exactly these runs.
-}
holdsLines : List (List Run) -> Query.Multiple msg -> Expectation
holdsLines lines found =
    Expect.all
        (Query.count (Expect.equal (List.length lines))
            :: List.indexedMap (\index runs -> Query.index index >> holdsRuns runs) lines
        )
        found


holdsRuns : List Run -> Query.Single msg -> Expectation
holdsRuns runs line =
    Expect.all
        ((Query.children [] >> Query.count (Expect.equal (List.length runs)))
            :: List.indexedMap (\index run -> Query.children [] >> Query.index index >> isRun run) runs
        )
        line


isRun : Run -> Query.Single msg -> Expectation
isRun run node =
    case run of
        Bare words ->
            node
                |> Expect.all
                    [ Query.has [ exactText words ]
                    , Query.hasNot [ tag "span" ]
                    ]

        Coloured name words ->
            Query.has [ tag "span", class ("tok-" ++ name), exactText words ] node


panel : Maybe Int -> FileContent -> Query.Single ()
panel line content =
    Piece.filePanel { path = "web/cart.go", content = content, line = line, onClose = () }
        |> Query.fromHtml


arrival : FileContent -> Main.Msg
arrival content =
    Main.FileLoaded "s1" "web/cart.go" (Ok content)


loaded : FileContent -> Main.Model
loaded content =
    Fixtures.fresh
        |> update (Main.BoardLoaded Nothing (Ok board))
        |> update (Main.FileOpened "s1" "web/cart.go" Nothing)
        |> update (arrival content)


update : Main.Msg -> Main.Model -> Main.Model
update msg model =
    Main.update msg model |> Tuple.first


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
    , sessions = [ { session = "s1", project = "/work/shop", cards = [ Fixtures.card ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] } ]
    }


metadata : Http.Metadata
metadata =
    { url = "", statusCode = 200, statusText = "", headers = Dict.empty }


lineNo : Int -> Test.Html.Selector.Selector
lineNo n =
    attribute (Html.Attributes.attribute "data-line" (String.fromInt n))


part : String -> Test.Html.Selector.Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
