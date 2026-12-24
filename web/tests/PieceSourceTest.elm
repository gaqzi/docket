module PieceSourceTest exposing (suite)

{-| How Piece.stack draws a source's line and the folded rest of its briefing.
-}

import Expect
import Html
import Html.Attributes
import Json.Encode as Encode
import Piece exposing (Activity(..))
import RichText exposing (Block(..), Inline(..), LinkKind(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText, tag, text)


type Msg
    = OpenedBead String
    | OpenedFile String (Maybe Int)
    | Toggled String Bool
    | OtherMsg


suite : Test
suite =
    describe "Piece.stack sources"
        [ lineSuite
        , foldSuite
        , linkSuite
        ]


lineSuite : Test
lineSuite =
    describe "the source line"
        [ test "a title follows the source's name in one text" <|
            \_ ->
                drawn { plain | name = "shop-42", title = Just "Pay by invoice" }
                    |> Query.find [ part "source-name" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ exactText "shop-42: Pay by invoice" ]
                        ]
        , test "it holds the name, a separator and the first line, with no label" <|
            \_ ->
                drawn plain
                    |> Expect.all
                        [ Query.find [ part "source-line" ]
                            >> Query.children []
                            >> Expect.all
                                [ Query.count (Expect.equal 3)
                                , Query.index 0 >> Query.has [ part "source-name", exactText "story-1" ]
                                , Query.index 1 >> Query.has [ exactText " · " ]
                                , Query.index 2 >> Query.has [ part "first-line", exactText "Where it stands." ]
                                ]
                        , Query.hasNot [ text "Briefing: " ]
                        ]
        , test "a code block's first line is drawn as code" <|
            \_ ->
                drawn { plain | briefing = [ CodeBlock { language = "", tokens = [ { class = "", text = "go test ./..." } ] } ] }
                    |> Query.find [ part "first-line" ]
                    |> Query.find [ tag "code" ]
                    |> Query.has [ exactText "go test ./..." ]
        ]


foldSuite : Test
foldSuite =
    describe "the rest"
        [ test "a briefing with more than its first line is a closed details with the line as summary" <|
            \_ ->
                drawn { plain | briefing = twoLines }
                    |> Query.find [ part "briefing" ]
                    |> Expect.all
                        [ Query.has [ tag "details" ]
                        , Query.hasNot [ openAttribute ]
                        , Query.find [ tag "summary" ] >> Query.has [ part "source-line" ]
                        , Query.find [ tag "summary" ] >> Query.hasNot [ text "What waits." ]
                        , Query.find [ part "rest" ]
                            >> Expect.all
                                [ Query.has [ tag "div", text "What waits." ]
                                , Query.hasNot [ text "Where it stands." ]
                                ]
                        ]
        , test "an open one has the open attribute" <|
            \_ ->
                drawn { plain | briefing = twoLines, open = True }
                    |> Query.find [ part "briefing" ]
                    |> Query.has [ tag "details", openAttribute ]
        , test "the blocks after the first line are drawn in the rest" <|
            \_ ->
                drawn { plain | briefing = [ Paragraph [ Text "Where it stands." ], ListBlock { ordered = False, start = 0, items = [ { task = Nothing, blocks = [ Paragraph [ Text "a" ] ] } ] } ] }
                    |> Query.find [ part "rest" ]
                    |> Query.find [ tag "ul" ]
                    |> Query.has [ tag "li", text "a" ]
        , test "toggling it sends the source's name and the new state" <|
            \_ ->
                drawn { plain | briefing = twoLines, open = True }
                    |> Query.find [ part "briefing" ]
                    |> Event.simulate (Event.custom "toggle" (toggled False))
                    |> Event.expect (Toggled "story-1" False)
        , test "a briefing with nothing after its first line is a div with nothing to open" <|
            \_ ->
                drawn plain
                    |> Expect.all
                        [ Query.find [ part "briefing" ] >> Query.has [ tag "div" ]
                        , Query.find [ part "source-line" ] >> Query.has [ tag "div" ]
                        , Query.hasNot [ tag "details" ]
                        , Query.hasNot [ part "rest" ]
                        ]
        , test "an empty briefing shows the source alone with nothing to open" <|
            \_ ->
                drawn { plain | briefing = [] }
                    |> Expect.all
                        [ sourceAlone
                        , Query.hasNot [ tag "details" ]
                        , Query.hasNot [ part "rest" ]
                        ]
        , test "a briefing that starts with a table shows the source alone and opens to the table" <|
            \_ ->
                drawn { plain | briefing = [ Table { align = [ RichText.AlignNone ], head = [ [ Text "port" ] ], rows = [] } ] }
                    |> Expect.all
                        [ sourceAlone
                        , Query.find [ part "briefing" ] >> Query.has [ tag "details" ]
                        , Query.find [ part "rest" ] >> Query.has [ tag "table" ]
                        ]
        , test "a briefing that starts with a rule shows the source alone and opens to the whole briefing" <|
            \_ ->
                drawn { plain | briefing = [ Rule, Paragraph [ Text "After the rule." ] ] }
                    |> Expect.all
                        [ sourceAlone
                        , Query.find [ part "briefing" ] >> Query.has [ tag "details" ]
                        , Query.find [ part "rest" ] >> Query.has [ tag "hr" ]
                        , Query.find [ part "rest" ] >> Query.has [ text "After the rule." ]
                        ]
        ]


linkSuite : Test
linkSuite =
    describe "links"
        [ test "a bead id in the first line opens the bead" <|
            \_ ->
                drawn { plain | briefing = [ Paragraph [ Text "Waits on dk-7." ] ] }
                    |> Query.find [ part "first-line" ]
                    |> Query.find [ part "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedBead "dk-7")
        , test "a path in the first line opens the file" <|
            \_ ->
                drawn { plain | briefing = [ Paragraph [ Text "See docs/a.md" ] ] }
                    |> Query.find [ part "first-line" ]
                    |> Query.find [ part "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedFile "docs/a.md" Nothing)
        , test "a web link in the first line is drawn as a link" <|
            \_ ->
                drawn { plain | briefing = [ Paragraph [ Link Web "https://example.com/docs" [ Text "the docs" ] ] ] }
                    |> Query.find [ part "first-line" ]
                    |> Query.find [ tag "a" ]
                    |> Query.has [ attribute (Html.Attributes.href "https://example.com/docs"), exactText "the docs" ]
        , test "a bead id in the rest opens the bead" <|
            \_ ->
                drawn { plain | briefing = [ Paragraph [ Text "Where it stands.", Break, Text "Waits on dk-7." ] ] }
                    |> Query.find [ part "rest" ]
                    |> Query.find [ part "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedBead "dk-7")
        , test "the source's own name is not a link" <|
            \_ ->
                drawn { plain | name = "dk-7" }
                    |> Query.find [ part "source-name" ]
                    |> Query.hasNot [ part "bead-link" ]
        ]



-- helpers


type alias Source =
    { name : String
    , title : Maybe String
    , briefing : RichText.Doc
    , open : Bool
    }


plain : Source
plain =
    { name = "story-1"
    , title = Nothing
    , briefing = [ Paragraph [ Text "Where it stands." ] ]
    , open = False
    }


twoLines : RichText.Doc
twoLines =
    RichText.fromText "Where it stands.\nWhat waits."


drawn : Source -> Query.Single Msg
drawn source =
    Piece.stack
        { session = "session-a"
        , activity = Inactive
        , sources =
            [ ( "one"
              , Just
                    { name = source.name
                    , title = source.title
                    , briefing = source.briefing
                    , open = source.open
                    , cards = [ ( "one", Html.p [] [ Html.text "card one" ] ) ]
                    }
              )
            ]
        , answered = 0
        , total = 1
        , sending = Nothing
        , refused = Nothing
        , onSend = OtherMsg
        , prefixes = [ "dk" ]
        , onBead = OpenedBead
        , onBeadHover = \_ _ -> OtherMsg
        , onBeadLeave = OtherMsg
        , onToggleBriefing = Toggled
        , waitingOpen = False
        , onToggleWaiting = \_ -> OtherMsg
        , project = "/work/shop"
        , onFile = OpenedFile
        , waiting = Nothing
        }
        |> Query.fromHtml
        |> Query.find [ part "source" ]


sourceAlone : Query.Single Msg -> Expect.Expectation
sourceAlone source =
    source
        |> Query.find [ part "source-line" ]
        |> Query.children []
        |> Expect.all
            [ Query.count (Expect.equal 1)
            , Query.index 0 >> Query.has [ part "source-name", exactText "story-1" ]
            ]


toggled : Bool -> Encode.Value
toggled open =
    Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool open ) ] ) ]


openAttribute : Selector
openAttribute =
    attribute (Html.Attributes.attribute "open" "")


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
