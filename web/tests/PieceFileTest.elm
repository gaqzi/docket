module PieceFileTest exposing (suite)

import Board
import Expect
import Fixtures
import Html
import Html.Attributes
import Piece exposing (Activity(..), Answer(..), FileContent(..), Place(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, tag, text)


type Msg
    = OpenedFile String
    | ClosedMsg
    | OtherMsg


suite : Test
suite =
    describe "file paths in pieces"
        [ cardLinks
        , stackLinks
        , panelSuite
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
                    |> Event.expect (OpenedFile "web/cart.go")
        , test "a link with a line shows the line and sends the path without it" <|
            \_ ->
                cardWith (\c -> { c | question = "See web/cart.go:3 now" })
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "web/cart.go:3" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "web/cart.go")
                        ]
        , test "an absolute path under the card's project links and sends the path as written" <|
            \_ ->
                cardWith (\c -> { c | question = "Read /work/shop/docs/a.md" })
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "/work/shop/docs/a.md" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "/work/shop/docs/a.md")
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
                        , Event.simulate Event.click >> Event.expect (OpenedFile "web/cart.go")
                        ]
        , test "a path in the why links" <|
            \_ ->
                cardWith (\c -> { c | why = "Because of docs/a.md" })
                    |> Query.findAll [ class "why" ]
                    |> Query.index 1
                    |> Query.find [ part "file-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "docs/a.md" ]
                        , Event.simulate Event.click >> Event.expect (OpenedFile "docs/a.md")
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
                cardWith (\c -> { c | details = [ { title = "About web/cart.go", body = "See docs/a.md too", option = Nothing } ] })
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
                        , Event.simulate Event.click >> Event.expect (OpenedFile "web/cart.go")
                        ]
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
                                [ Query.has [ text "package cart\n\n// Carts are kept a day.\n" ]
                                , Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                                ]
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
                [ FileLoading, FileShown "x", FileFailed "no" ]
                    |> List.map
                        (\content ->
                            panel content
                                |> Query.find [ part "close" ]
                                |> Event.simulate Event.click
                                |> Event.toResult
                        )
                    |> Expect.equal [ Ok ClosedMsg, Ok ClosedMsg, Ok ClosedMsg ]
        , test "the close control is a button" <|
            \_ ->
                panel (FileShown "x")
                    |> Query.find [ part "close" ]
                    |> Query.has [ tag "button" ]
        ]


panel : FileContent -> Query.Single Msg
panel content =
    Piece.filePanel { path = "web/cart.go", content = content, onClose = ClosedMsg }
        |> Query.fromHtml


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
        , onFieldFocus = OtherMsg
        , onFieldBlur = OtherMsg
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
        , sources = [ { name = "story-1", briefing = briefing, cards = [ ( "card-1", Html.p [] [ Html.text "card one" ] ) ] } ]
        , answered = 0
        , total = 1
        , onSend = OtherMsg
        , prefixes = []
        , onBead = \_ -> OtherMsg
        , onBeadHover = \_ _ -> OtherMsg
        , onBeadLeave = OtherMsg
        , project = "/work/shop"
        , onFile = OpenedFile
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
