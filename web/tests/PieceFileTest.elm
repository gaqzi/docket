module PieceFileTest exposing (suite)

import Board
import Expect
import Fixtures exposing (emptyDetail)
import Html
import Html.Attributes
import Json.Decode as Decode
import Piece exposing (Activity(..), Answer(..), FileContent(..), Place(..))
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, id, tag, text)


type Msg
    = OpenedFile String (Maybe Int)
    | ClosedMsg
    | OtherMsg


suite : Test
suite =
    describe "file paths in pieces"
        [ cardLinks
        , stackLinks
        , panelSuite
        , fileLinesSuite
        ]


cardLinks : Test
cardLinks =
    describe "Piece.card paths"
        [ test "a path in the question is a file-link a holding exactly the matched text, the rest stays text" <|
            \_ ->
                cardWith (\c -> { c | question = "Does web/cart.go keep carts?" })
                    |> Query.find [ part "question" ]
                    |> Expect.all
                        [ Query.find [ part "file-link" ] >> Query.has [ tag "a", exactText "web/cart.go" ]
                        , Query.has [ text "Does ", text " keep carts?" ]
                        , Query.findAll [ part "file-link" ] >> Query.count (Expect.equal 1)
                        ]
        , test "clicking the link sends the path to onFile" <|
            \_ ->
                cardWith (\c -> { c | question = "Does web/cart.go keep carts?" })
                    |> Query.find [ part "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedFile "web/cart.go" Nothing)
        , test "a link with a line shows the line and sends the path without it and the line beside it" <|
            \_ ->
                cardWith (\c -> { c | question = "See web/cart.go:3 now" })
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "web/cart.go:3" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "web/cart.go" (Just 3))
                        ]
        , test "a line of 0 is sent as written" <|
            \_ ->
                cardWith (\c -> { c | question = "See web/cart.go:0 now" })
                    |> Query.find [ part "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedFile "web/cart.go" (Just 0))
        , test "an absolute path under the card's project links and sends the path as written" <|
            \_ ->
                cardWith (\c -> { c | question = "Read /work/shop/docs/a.md" })
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "/work/shop/docs/a.md" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "/work/shop/docs/a.md" Nothing)
                        ]
        , test "an absolute path under the card's project with a line sends the path and the line apart" <|
            \_ ->
                cardWith (\c -> { c | question = "See /work/shop/web/cart.go:3" })
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "/work/shop/web/cart.go:3" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "/work/shop/web/cart.go" (Just 3))
                        ]
        , test "an absolute path outside the card's project stays plain text" <|
            \_ ->
                cardWith (\c -> { c | question = "Read /etc/hosts.conf" })
                    |> Expect.all
                        [ Query.hasNot [ part "file-link" ]
                        , Query.has [ text "Read /etc/hosts.conf" ]
                        ]
        , test "a file name with no slash stays plain text" <|
            \_ ->
                cardWith (\c -> { c | question = "Read README.md" })
                    |> Query.hasNot [ part "file-link" ]
        , test "a path and a bead id in one text are each a link" <|
            \_ ->
                cardWith (\c -> { c | question = "Does sh-12 change web/cart.go?" })
                    |> Expect.all
                        [ Query.findAll [ part "bead-link" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ part "file-link" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a path in the recommendation links" <|
            \_ ->
                cardWith (\c -> { c | recommendation = "Follow web/cart.go" })
                    |> Query.findAll [ class "why" ]
                    |> Query.index 0
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "web/cart.go" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "web/cart.go" Nothing)
                        ]
        , test "a path in the why links" <|
            \_ ->
                cardWith (\c -> { c | why = "Because of docs/a.md", whyDoc = RichText.fromText "Because of docs/a.md" })
                    |> Query.find [ class "why" ]
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "docs/a.md" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "docs/a.md" Nothing)
                        ]
        , test "a path in an option links and keeps the rest of the option" <|
            \_ ->
                cardWith (\c -> { c | options = [ "plain", "edit web/cart.go" ] })
                    |> Expect.all
                        [ Query.find [ part "file-link" ] >> Query.has [ tag "a", exactText "web/cart.go" ]
                        , Query.has [ text "edit " ]
                        , Query.findAll [ part "file-link" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a path in a detail's title and body links" <|
            \_ ->
                cardWith (\c -> { c | details = [ { emptyDetail | title = "About web/cart.go", body = "See docs/a.md too", bodyDoc = RichText.fromText "See docs/a.md too" } ] })
                    |> Expect.all
                        [ Query.findAll [ part "file-link" ] >> Query.count (Expect.equal 2)
                        , Query.has [ part "file-link", exactText "web/cart.go" ]
                        , Query.has [ part "file-link", exactText "docs/a.md" ]
                        ]
        ]


stackLinks : Test
stackLinks =
    describe "Piece.stack paths"
        [ test "a path in a source's briefing is a file-link that sends the path to onFile" <|
            \_ ->
                stackWithBriefing "the cart, see web/cart.go"
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ tag "a", exactText "web/cart.go" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "web/cart.go" Nothing)
                        ]
        , test "a path with a line in a briefing sends the line too" <|
            \_ ->
                stackWithBriefing "the cart, see web/cart.go:3"
                    |> Query.find [ part "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedFile "web/cart.go" (Just 3))
        , test "the briefing's other words stay text" <|
            \_ ->
                stackWithBriefing "the cart, see web/cart.go"
                    |> Query.has [ text "the cart, see " ]
        , test "an absolute path outside the project in a briefing stays plain text" <|
            \_ ->
                stackWithBriefing "the cart, see /etc/hosts.conf"
                    |> Expect.all
                        [ Query.hasNot [ part "file-link" ]
                        , Query.has [ text "the cart, see /etc/hosts.conf" ]
                        ]
        ]


panelSuite : Test
panelSuite =
    describe "Piece.filePanel"
        [ test "it is the file-panel piece holding the path" <|
            \_ ->
                panel (FileShown "text")
                    |> Expect.all
                        [ Query.has [ piece "file-panel" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "web/cart.go" ]
                        ]
        , test "it is loading with just the path and a close button" <|
            \_ ->
                panel FileLoading
                    |> Expect.all
                        [ Query.has [ state "loading" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "web/cart.go" ]
                        , Query.has [ part "close" ]
                        , Query.hasNot [ part "text" ]
                        , Query.hasNot [ part "error" ]
                        ]
        , test "shown it holds the text in one block that keeps line breaks" <|
            \_ ->
                panel (FileShown "package cart\n\n// Carts are kept a day.\n")
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.findAll [ part "text" ] >> Query.count (Expect.equal 1)
                        , Query.find [ part "text" ]
                            >> Expect.all
                                [ Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                                , Query.findAll [ part "line" ] >> Query.count (Expect.equal 3)
                                ]
                        , Query.hasNot [ part "error" ]
                        ]
        , test "shown it holds one line element per line, numbered from 1, each with its own text and break" <|
            \_ ->
                panel (FileShown "package cart\n\n// Carts are kept a day.\n")
                    |> Query.find [ part "text" ]
                    |> Query.findAll [ part "line" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 3)
                        , Query.index 0 >> Query.has [ lineNo 1, exactText "package cart\n" ]
                        , Query.index 1 >> Query.has [ lineNo 2, exactText "\n" ]
                        , Query.index 2 >> Query.has [ lineNo 3, exactText "// Carts are kept a day.\n" ]
                        ]
        , test "with no line, no line is marked" <|
            \_ ->
                panel (FileShown "package cart\n\n// Carts are kept a day.\n")
                    |> Query.findAll [ marked ]
                    |> Query.count (Expect.equal 0)
        , test "with a line the file has, that line alone is marked" <|
            \_ ->
                panelAt (Just 3) (FileShown "package cart\n\n// Carts are kept a day.\n")
                    |> Query.findAll [ marked ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ lineNo 3, exactText "// Carts are kept a day.\n" ]
                        ]
        , test "a line past the last marks none and the whole text shows" <|
            \_ ->
                panelAt (Just 4) (FileShown "package cart\n\n// Carts are kept a day.\n")
                    |> Expect.all
                        [ Query.findAll [ marked ] >> Query.count (Expect.equal 0)
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.count (Expect.equal 3)
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 0 >> Query.has [ exactText "package cart\n" ]
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 1 >> Query.has [ exactText "\n" ]
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 2 >> Query.has [ exactText "// Carts are kept a day.\n" ]
                        ]
        , test "a line of 0 marks none and the whole text shows" <|
            \_ ->
                panelAt (Just 0) (FileShown "package cart\n\n// Carts are kept a day.\n")
                    |> Expect.all
                        [ Query.findAll [ marked ] >> Query.count (Expect.equal 0)
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.count (Expect.equal 3)
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 0 >> Query.has [ exactText "package cart\n" ]
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 1 >> Query.has [ exactText "\n" ]
                        , Query.find [ part "text" ] >> Query.findAll [ part "line" ] >> Query.index 2 >> Query.has [ exactText "// Carts are kept a day.\n" ]
                        ]
        , test "the text block keeps its white-space with lines inside it" <|
            \_ ->
                panelAt (Just 1) (FileShown "a\nb")
                    |> Query.find [ part "text" ]
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                        , Query.findAll [ part "line" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ part "line" ] >> Query.index 0 >> Query.has [ exactText "a\n" ]
                        , Query.findAll [ part "line" ] >> Query.index 1 >> Query.has [ exactText "b" ]
                        ]
        , test "the line elements carry the id the page scrolls to" <|
            \_ ->
                panelAt (Just 2) (FileShown "a\nb\n")
                    |> Query.findAll [ part "line" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ id "file-line-1" ]
                        , Query.index 1 >> Query.has [ id "file-line-2" ]
                        ]
        , test "shown with an image it holds one img of the type's data URL and no text" <|
            \_ ->
                panel (FileImage "image/png" "iVBORw0KGgo=")
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.findAll [ part "image" ] >> Query.count (Expect.equal 1)
                        , Query.find [ part "image" ] >> Query.has [ tag "img", attribute (Html.Attributes.src "data:image/png;base64,iVBORw0KGgo=") ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "web/cart.go" ]
                        , Query.has [ part "close" ]
                        , Query.hasNot [ part "text" ]
                        , Query.hasNot [ part "error" ]
                        ]
        , test "the error state shows the error text and the path, and no file text" <|
            \_ ->
                panel (FileFailed "web/gone.go was not found in /work/shop")
                    |> Expect.all
                        [ Query.has [ state "error" ]
                        , Query.find [ part "error" ] >> Query.has [ exactText "web/gone.go was not found in /work/shop" ]
                        , Query.find [ part "path" ] >> Query.has [ exactText "web/cart.go" ]
                        , Query.hasNot [ part "text" ]
                        ]
        , test "the close button sends onClose in every state" <|
            \_ ->
                [ FileLoading, FileShown "x", FileImage "image/gif" "R0lGOA==", FileFailed "no" ]
                    |> List.map
                        (\content ->
                            panel content
                                |> Query.find [ part "close" ]
                                |> Event.simulate Event.click
                                |> Event.toResult
                        )
                    |> Expect.equal [ Ok ClosedMsg, Ok ClosedMsg, Ok ClosedMsg, Ok ClosedMsg ]
        , test "the close control is a button" <|
            \_ ->
                panel (FileShown "x")
                    |> Query.find [ part "close" ]
                    |> Query.has [ tag "button" ]
        ]


fileLinesSuite : Test
fileLinesSuite =
    describe "Piece.fileLines"
        [ test "a final break ends the last line without starting another" <|
            \_ ->
                Piece.fileLines "package cart\n\n// Carts are kept a day.\n"
                    |> Expect.equal [ "package cart\n", "\n", "// Carts are kept a day.\n" ]
        , test "no text is no lines" <|
            \_ -> Piece.fileLines "" |> Expect.equal []
        , test "a last line with no break is kept as it is" <|
            \_ -> Piece.fileLines "a\nb" |> Expect.equal [ "a\n", "b" ]
        , test "a lone break is one empty line" <|
            \_ -> Piece.fileLines "\n" |> Expect.equal [ "\n" ]
        ]


panel : FileContent -> Query.Single Msg
panel content =
    panelAt Nothing content


panelAt : Maybe Int -> FileContent -> Query.Single Msg
panelAt line content =
    Piece.filePanel { path = "web/cart.go", content = content, line = line, onClose = ClosedMsg }
        |> Query.fromHtml


lineNo : Int -> Test.Html.Selector.Selector
lineNo n =
    attribute (Html.Attributes.attribute "data-line" (String.fromInt n))


marked : Test.Html.Selector.Selector
marked =
    attribute (Html.Attributes.attribute "data-marked" "true")


cardWith : (Board.Card -> Board.Card) -> Query.Single Msg
cardWith change =
    Piece.card
        { position = 1
        , card = change Fixtures.card
        , answer = Open
        , place = NoPlace
        , details = \_ -> True
        , optionDetails = Nothing
        , onPick = \_ -> OtherMsg
        , onPark = OtherMsg
        , onType = \_ -> OtherMsg
        , onUse = OtherMsg
        , onEnter = OtherMsg
        , onToggle = \_ _ -> OtherMsg
        , onFocus = OtherMsg
        , onChip = OtherMsg
        , onFieldFocus = OtherMsg
        , onFieldBlur = OtherMsg
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = OtherMsg }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b" ]
        , typed = ""
        , prefixes = [ "sh" ]
        , onBead = \_ -> OtherMsg
        , onBeadHover = \_ _ -> OtherMsg
        , onBeadLeave = OtherMsg
        , project = "/work/shop"
        , onFile = OpenedFile
        }
        |> Query.fromHtml


stackWithBriefing : String -> Query.Single Msg
stackWithBriefing briefing =
    Piece.stack
        { session = "session-a"
        , activity = Inactive
        , sources = [ ( "card-1", Just { name = "story-1", title = Nothing, briefing = RichText.fromText briefing, open = False, cards = [ ( "card-1", Html.p [] [ Html.text "card one" ] ) ] } ) ]
        , answered = 0
        , total = 1
        , sending = Nothing
        , refused = Nothing
        , onSend = OtherMsg
        , prefixes = []
        , onBead = \_ -> OtherMsg
        , onBeadHover = \_ _ -> OtherMsg
        , onBeadLeave = OtherMsg
        , onToggleBriefing = \_ _ -> OtherMsg
        , waitingOpen = False
        , onToggleWaiting = \_ -> OtherMsg
        , project = "/work/shop"
        , onFile = OpenedFile
        , waiting = Nothing
        }
        |> Query.fromHtml


piece : String -> Test.Html.Selector.Selector
piece name =
    attribute (Html.Attributes.attribute "data-piece" name)


state : String -> Test.Html.Selector.Selector
state name =
    attribute (Html.Attributes.attribute "data-state" name)


part : String -> Test.Html.Selector.Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
