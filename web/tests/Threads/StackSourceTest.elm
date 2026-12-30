module Threads.StackSourceTest exposing (suite)

{-| How StackView.stack draws a source's line and the rest of its briefing,
folded or not.
-}

import Expect
import Html
import Html.Attributes
import Json.Encode as Encode
import Kit.RichText as RichText exposing (Block(..), Inline(..), LinkKind(..))
import Kit.RichView as RichView
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, tag, text)
import TestQuery exposing (dataPart, openAttribute)
import Threads.StackView as StackView
import ViewFixtures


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
                drawnSource { plain | name = "shop-42", title = Just "Pay by invoice" }
                    |> Query.find [ dataPart "source-name" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ exactText "shop-42: Pay by invoice" ]
                        ]
        , test "it holds the name, a separator and the first line, with no label" <|
            \_ ->
                drawnSource plain
                    |> Expect.all
                        [ Query.find [ dataPart "source-line" ]
                            >> Query.children []
                            >> Expect.all
                                [ Query.count (Expect.equal 3)
                                , Query.index 0 >> Query.has [ dataPart "source-name", exactText "story-1" ]
                                , Query.index 1 >> Query.has [ exactText " · " ]
                                , Query.index 2 >> Query.has [ dataPart "first-line", exactText "Where it stands." ]
                                ]
                        , Query.hasNot [ text "Briefing: " ]
                        ]
        , test "a code block's first line is drawn as code" <|
            \_ ->
                drawnSource { plain | briefing = [ CodeBlock { language = "", tokens = [ { class = "", text = "go test ./..." } ] } ] }
                    |> Query.find [ dataPart "first-line" ]
                    |> Query.find [ tag "code" ]
                    |> Query.has [ exactText "go test ./..." ]
        ]


foldSuite : Test
foldSuite =
    describe "the rest"
        [ test "a folded briefing is a closed details with the line as summary" <|
            \_ ->
                drawnSource { plain | briefing = twoLines, folded = True }
                    |> Query.find [ dataPart "briefing" ]
                    |> Expect.all
                        [ Query.has [ tag "details" ]
                        , Query.hasNot [ openAttribute ]
                        , Query.find [ tag "summary" ] >> Query.has [ dataPart "source-line" ]
                        , Query.find [ tag "summary" ] >> Query.hasNot [ text "What waits." ]
                        , Query.find [ dataPart "rest" ]
                            >> Expect.all
                                [ Query.has [ tag "div", text "What waits." ]
                                , Query.hasNot [ text "Where it stands." ]
                                ]
                        ]
        , test "one not folded has the open attribute" <|
            \_ ->
                drawnSource { plain | briefing = twoLines, folded = False }
                    |> Query.find [ dataPart "briefing" ]
                    |> Query.has [ tag "details", openAttribute ]
        , test "the blocks after the first line are drawn in the rest" <|
            \_ ->
                drawnSource { plain | briefing = [ Paragraph [ Text "Where it stands." ], ListBlock { ordered = False, start = 0, items = [ { task = Nothing, blocks = [ Paragraph [ Text "a" ] ] } ] } ] }
                    |> Query.find [ dataPart "rest" ]
                    |> Query.find [ tag "ul" ]
                    |> Query.has [ tag "li", text "a" ]
        , test "toggling it sends the set's name and the new state" <|
            \_ ->
                drawnSource { plain | briefing = twoLines, folded = False }
                    |> Query.find [ dataPart "briefing" ]
                    |> Event.simulate (Event.custom "toggle" (toggled False))
                    |> Event.expect (Toggled "story-1-set" False)
        , test "a briefing with nothing after its first line is a div with nothing to open" <|
            \_ ->
                drawnSource plain
                    |> Expect.all
                        [ Query.find [ dataPart "briefing" ] >> Query.has [ tag "div" ]
                        , Query.find [ dataPart "source-line" ] >> Query.has [ tag "div" ]
                        , Query.hasNot [ tag "details" ]
                        , Query.hasNot [ dataPart "rest" ]
                        ]
        , test "an empty briefing shows the source alone with nothing to open" <|
            \_ ->
                drawnSource { plain | briefing = [] }
                    |> Expect.all
                        [ sourceAlone
                        , Query.hasNot [ tag "details" ]
                        , Query.hasNot [ dataPart "rest" ]
                        ]
        , test "a briefing that starts with a table shows the source alone and opens to the table" <|
            \_ ->
                drawnSource { plain | briefing = [ Table { align = [ RichText.AlignNone ], head = [ [ Text "port" ] ], rows = [] } ] }
                    |> Expect.all
                        [ sourceAlone
                        , Query.find [ dataPart "briefing" ] >> Query.has [ tag "details" ]
                        , Query.find [ dataPart "rest" ] >> Query.has [ tag "table" ]
                        ]
        , test "a briefing that starts with a rule shows the source alone and opens to the whole briefing" <|
            \_ ->
                drawnSource { plain | briefing = [ Rule, Paragraph [ Text "After the rule." ] ] }
                    |> Expect.all
                        [ sourceAlone
                        , Query.find [ dataPart "briefing" ] >> Query.has [ tag "details" ]
                        , Query.find [ dataPart "rest" ] >> Query.has [ tag "hr" ]
                        , Query.find [ dataPart "rest" ] >> Query.has [ text "After the rule." ]
                        ]
        ]


linkSuite : Test
linkSuite =
    describe "links"
        [ test "a bead id in the first line opens the bead" <|
            \_ ->
                drawnSource { plain | briefing = [ Paragraph [ Text "Waits on dk-7." ] ] }
                    |> Query.find [ dataPart "first-line" ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedBead "dk-7")
        , test "a path in the first line opens the file" <|
            \_ ->
                drawnSource { plain | briefing = [ Paragraph [ Text "See docs/a.md" ] ] }
                    |> Query.find [ dataPart "first-line" ]
                    |> Query.find [ dataPart "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedFile "docs/a.md" Nothing)
        , test "a web link in the first line is drawn as a link" <|
            \_ ->
                drawnSource { plain | briefing = [ Paragraph [ Link Web "https://example.com/docs" [ Text "the docs" ] ] ] }
                    |> Query.find [ dataPart "first-line" ]
                    |> Query.find [ tag "a" ]
                    |> Query.has [ attribute (Html.Attributes.href "https://example.com/docs"), exactText "the docs" ]
        , test "a bead id in the rest opens the bead" <|
            \_ ->
                drawnSource { plain | briefing = [ Paragraph [ Text "Where it stands.", Break, Text "Waits on dk-7." ] ] }
                    |> Query.find [ dataPart "rest" ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedBead "dk-7")
        , test "the source's own name is not a link" <|
            \_ ->
                drawnSource { plain | name = "dk-7" }
                    |> Query.find [ dataPart "source-name" ]
                    |> Query.hasNot [ dataPart "bead-link" ]
        ]



-- helpers


type alias Source =
    { name : String
    , title : Maybe String
    , briefing : RichText.Doc
    , folded : Bool
    }


plain : Source
plain =
    { name = "story-1"
    , title = Nothing
    , briefing = [ Paragraph [ Text "Where it stands." ] ]
    , folded = False
    }


twoLines : RichText.Doc
twoLines =
    RichText.fromText "Where it stands.\nWhat waits."


drawnSource : Source -> Query.Single Msg
drawnSource source =
    let
        base : StackView.StackConfig Msg
        base =
            ViewFixtures.stackConfig OtherMsg

        links : RichView.Links Msg
        links =
            ViewFixtures.links OtherMsg
    in
    StackView.stack
        { base
            | sources =
                [ ( "one"
                  , Just
                        { name = source.name
                        , set = "story-1-set"
                        , stop = Nothing
                        , title = source.title
                        , briefing = source.briefing
                        , folded = source.folded
                        , cards = [ ( "one", Html.p [] [ Html.text "card one" ] ) ]
                        , topic = Nothing
                        , indented = False
                        , followUp = False
                        , named = True
                        , repeated = False
                        }
                  )
                ]
            , total = 1
            , links =
                { links
                    | prefixes = [ "dk" ]
                    , onBead = OpenedBead
                    , project = "/work/shop"
                    , onFile = OpenedFile
                }
            , onToggleBriefing = Toggled
        }
        |> Query.fromHtml
        |> Query.find [ dataPart "source" ]


sourceAlone : Query.Single Msg -> Expect.Expectation
sourceAlone source =
    source
        |> Query.find [ dataPart "source-line" ]
        |> Query.children []
        |> Expect.all
            [ Query.count (Expect.equal 1)
            , Query.index 0 >> Query.has [ dataPart "source-name", exactText "story-1" ]
            ]


toggled : Bool -> Encode.Value
toggled open =
    Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool open ) ] ) ]
