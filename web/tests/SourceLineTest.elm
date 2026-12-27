module SourceLineTest exposing (suite)

{-| The line under a stack: a source, its bead title, and its briefing's first
line, with the rest folded; and when the page asks for the titles.
-}

import Api
import Bead exposing (Bead)
import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText, tag, text)


suite : Test
suite =
    describe "a source's line"
        [ scenarios
        , toggling
        , whichSources
        , askingTitles
        , hovering
        ]


scenarios : Test
scenarios =
    describe "scenarios"
        [ test "a source that is a bead shows its title and the briefing's first line, the rest not shown" <|
            \_ ->
                after [ loaded [ invoiceFlow ], titled "shop-42" "Pay by invoice" ]
                    |> sourceOf "invoice-flow"
                    |> Expect.all
                        [ reads "shop-42: Pay by invoice" (Just "Blocks the invoice endpoint and its tests.")
                        , isClosed
                        , Query.find [ part "rest" ] >> Query.has [ text "Done meanwhile: the mailer is stubbed." ]
                        ]
        , test "the owner opens the rest of the briefing by clicking the source line" <|
            \_ ->
                after [ loaded [ invoiceFlow ], titled "shop-42" "Pay by invoice", Main.BriefingToggled "invoice-flow" "shop-42" True ]
                    |> sourceOf "invoice-flow"
                    |> Expect.all
                        [ isOpen
                        , Query.find [ part "rest" ] >> Query.has [ text "Done meanwhile: the mailer is stubbed." ]
                        ]
        , test "a source that is no bead shows its text and the briefing's first line" <|
            \_ ->
                after [ loaded [ ormPost ] ]
                    |> sourceOf "orm-post"
                    |> reads "Draft: Why I stopped using an ORM" (Just "Blocks the outline.")
        , test "a bead whose title cannot be fetched shows its id alone" <|
            \_ ->
                after [ loaded [ invoiceFlow ], Main.BeadTitled "shop-42" (Err "shop-42 was not found") ]
                    |> sourceOf "invoice-flow"
                    |> reads "shop-42" (Just "Blocks the invoice endpoint and its tests.")
        , test "a bead whose title is on its way shows its id alone" <|
            \_ ->
                after [ loaded [ invoiceFlow ] ]
                    |> sourceOf "invoice-flow"
                    |> reads "shop-42" (Just "Blocks the invoice endpoint and its tests.")
        , test "the owner closes the briefing again" <|
            \_ ->
                after
                    [ loaded [ invoiceFlow ]
                    , Main.BriefingToggled "invoice-flow" "shop-42" True
                    , Main.BriefingToggled "invoice-flow" "shop-42" False
                    ]
                    |> sourceOf "invoice-flow"
                    |> isClosed
        , test "six bead sources are asked one title at a time, the next when a reply arrives" <|
            \_ ->
                asked (loaded sixStacks :: List.map (\n -> titled ("shop-" ++ n) ("Title " ++ n)) sixNumbers)
                    |> Expect.equal
                        [ [ titleRequest "shop-1" ]
                        , [ titleRequest "shop-2" ]
                        , [ titleRequest "shop-3" ]
                        , [ titleRequest "shop-4" ]
                        , [ titleRequest "shop-5" ]
                        , [ titleRequest "shop-6" ]
                        , []
                        ]
        , test "the board load and each reply send a request while there is a next title, and none after the sixth" <|
            \_ ->
                sends (loaded sixStacks :: List.map (\n -> titled ("shop-" ++ n) ("Title " ++ n)) sixNumbers)
                    |> Expect.equal [ True, True, True, True, True, True, False ]
        , test "after the sixth reply every source line shows its bead's title" <|
            \_ ->
                after (loaded sixStacks :: List.map (\n -> titled ("shop-" ++ n) ("Title " ++ n)) sixNumbers)
                    |> Query.findAll [ part "source-name" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 6)
                        , Query.index 0 >> Query.has [ exactText "shop-1: Title 1" ]
                        , Query.index 1 >> Query.has [ exactText "shop-2: Title 2" ]
                        , Query.index 2 >> Query.has [ exactText "shop-3: Title 3" ]
                        , Query.index 3 >> Query.has [ exactText "shop-4: Title 4" ]
                        , Query.index 4 >> Query.has [ exactText "shop-5: Title 5" ]
                        , Query.index 5 >> Query.has [ exactText "shop-6: Title 6" ]
                        ]
        ]


toggling : Test
toggling =
    describe "which briefings are open"
        [ test "toggling the drawn briefing sends its session, source and state" <|
            \_ ->
                after [ loaded [ invoiceFlow ] ]
                    |> sourceOf "invoice-flow"
                    |> Query.find [ part "briefing" ]
                    |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool True ) ] ) ]))
                    |> Event.expect (Main.BriefingToggled "invoice-flow" "shop-42" True)
        , test "opening one source's briefing leaves the same source of another session closed" <|
            \_ ->
                after [ loaded twoSessionsOneSource, Main.BriefingToggled "invoice-flow" "shop-42" True ]
                    |> sourceOf "refunds"
                    |> isClosed
        , test "opening one source's briefing leaves another source of the session closed" <|
            \_ ->
                after [ loaded [ twoSources ], Main.BriefingToggled "invoice-flow" "shop-42" True ]
                    |> Query.findAll [ part "briefing" ]
                    |> Query.index 1
                    |> isClosed
        , test "toggling a briefing asks nothing" <|
            \_ ->
                Main.requestsFor (modelAfter [ loaded [ invoiceFlow ] ]) (Main.BriefingToggled "invoice-flow" "shop-42" True)
                    |> Expect.equal []
        , test "folding a BriefingToggled message into a fresh page opens the briefing" <|
            \_ ->
                Main.restore [ loaded [ invoiceFlow ], Main.BriefingToggled "invoice-flow" "shop-42" True ] Fixtures.fresh
                    |> viewing
                    |> sourceOf "invoice-flow"
                    |> isOpen
        , test "modelDecoder reads back the open briefing encodeModel wrote" <|
            \_ ->
                modelAfter [ loaded [ invoiceFlow ], Main.BriefingToggled "invoice-flow" "shop-42" True ]
                    |> Main.encodeModel
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (viewing >> sourceOf "invoice-flow" >> isOpen)
                    |> Result.withDefault (Expect.fail "the encoded model did not decode")
        ]


whichSources : Test
whichSources =
    describe "which source is a bead"
        (List.map beadSource
            [ ( "one id of a known prefix is asked", "shop-42", [ titleRequest "shop-42" ] )
            , ( "a dotted id of a known prefix is asked", "shop-5lb.76", [ titleRequest "shop-5lb.76" ] )
            , ( "an id of an unknown prefix is not", "story-1", [] )
            , ( "an id with words after it is not", "shop-42 follow-up", [] )
            , ( "an id with words before it is not", "see shop-42", [] )
            , ( "two ids are not", "shop-1 shop-2", [] )
            , ( "a file path holding an id is not", "docs/shop-42.md", [] )
            ]
        )


askingTitles : Test
askingTitles =
    describe "asking for titles"
        [ test "a later board that brings the prefix asks for the source's title" <|
            \_ ->
                asked
                    [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "/home/ba", running = [], prefixes = [], units = [], sessions = [ invoiceFlow ] })
                    , Main.BoardChanged Nothing { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "/home/ba", running = [], prefixes = [ "shop" ], units = [], sessions = [] }
                    ]
                    |> Expect.equal [ [], [ titleRequest "shop-42" ] ]
        , test "a page restored from a report asks for a title whose reply the report does not hold" <|
            \_ ->
                let
                    restoring : Main.Model
                    restoring =
                        Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection } |> Tuple.first

                    saved : Maybe Main.Model
                    saved =
                        modelAfter [ loaded [ invoiceFlow ] ]
                            |> Main.encodeModel
                            |> Decode.decodeValue Main.modelDecoder
                            |> Result.toMaybe

                    restored : Main.Model
                    restored =
                        update (Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = saved })) restoring
                in
                Main.requestsFor restored (changed [])
                    |> Expect.equal [ titleRequest "shop-42" ]
        , test "titles are asked in the order the page draws the sources, a project's stacks together" <|
            \_ ->
                asked
                    [ loaded
                        [ stackOf "a" "shop-1" "x"
                        , { session = "b", project = "/home/ba/workspace/blog", cards = [ cardOf "cb" "shop-2" "x" ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }
                        , stackOf "c" "shop-3" "x"
                        ]
                    , titled "shop-1" "One"
                    , titled "shop-3" "Three"
                    ]
                    |> Expect.equal
                        [ [ titleRequest "shop-1" ]
                        , [ titleRequest "shop-3" ]
                        , [ Api.beadRequest "page-1" "shop-2" "/home/ba/workspace/blog" ]
                        ]
        , test "a source with no card left to draw is not asked" <|
            \_ ->
                let
                    card : Board.Card
                    card =
                        cardOf "c1" "shop-1" "x"
                in
                asked [ loaded [ { session = "a", project = shop, cards = [ { card | status = Board.Sent } ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] } ] ]
                    |> Expect.equal [ [] ]
        , test "a board that changes while a title is on its way asks nothing, and the reply asks the new source" <|
            \_ ->
                asked
                    [ loaded [ stackOf "a" "shop-1" "x" ]
                    , changed [ stackOf "b" "shop-2" "x" ]
                    , titled "shop-1" "One"
                    ]
                    |> Expect.equal [ [ titleRequest "shop-1" ], [], [ titleRequest "shop-2" ] ]
        , test "a failed title is passed over for the next and not asked again when the board changes" <|
            \_ ->
                asked
                    [ loaded [ stackOf "a" "shop-1" "x", stackOf "b" "shop-2" "x" ]
                    , Main.BeadTitled "shop-1" (Err "too many beads are being read, try again")
                    , titled "shop-2" "Two"
                    , changed [ stackOf "c" "shop-1" "x" ]
                    ]
                    |> Expect.equal [ [ titleRequest "shop-1" ], [ titleRequest "shop-2" ], [], [] ]
        , test "a bead that is the source of two stacks is asked once" <|
            \_ ->
                asked [ loaded twoSessionsOneSource, titled "shop-42" "Pay by invoice", changed [ stackOf "third" "shop-42" "x" ] ]
                    |> Expect.equal [ [ titleRequest "shop-42" ], [], [] ]
        ]


hovering : Test
hovering =
    describe "titles and hovered links"
        [ test "a board asks nothing for a source whose hover request is on its way, and the reply names it" <|
            \_ ->
                let
                    msgs : List Main.Msg
                    msgs =
                        [ hover "shop-42", loaded [ invoiceFlow ], titled "shop-42" "Pay by invoice" ]
                in
                ( asked msgs, modelAfter msgs )
                    |> Expect.all
                        [ Tuple.first >> Expect.equal [ [ titleRequest "shop-42" ], [], [] ]
                        , Tuple.second >> viewing >> sourceOf "invoice-flow" >> reads "shop-42: Pay by invoice" (Just "Blocks the invoice endpoint and its tests.")
                        ]
        , test "a hover while the title is on its way asks nothing" <|
            \_ ->
                asked [ loaded [ invoiceFlow ], hover "shop-42" ]
                    |> Expect.equal [ [ titleRequest "shop-42" ], [] ]
        , test "a hover after the title failed asks again" <|
            \_ ->
                asked [ loaded [ invoiceFlow ], Main.BeadTitled "shop-42" (Err "nope"), hover "shop-42" ]
                    |> Expect.equal [ [ titleRequest "shop-42" ], [], [ titleRequest "shop-42" ] ]
        , test "another bead's hover reply does not ask the next title while one is on its way" <|
            \_ ->
                asked
                    [ loaded [ stackOf "a" "shop-1" "x", stackOf "b" "shop-2" "x" ]
                    , hover "shop-9"
                    , titled "shop-9" "Nine"
                    ]
                    |> Expect.equal [ [ titleRequest "shop-1" ], [ titleRequest "shop-9" ], [] ]
        ]



-- helpers


beadSource : ( String, String, List Api.Request ) -> Test
beadSource ( name, source, requests ) =
    test name <|
        \_ ->
            asked [ loaded [ stackOf "a" source "x" ] ]
                |> Expect.equal [ requests ]


{-| What each message asks for, the messages applied in order to a fresh page.
-}
asked : List Main.Msg -> List (List Api.Request)
asked msgs =
    List.foldl
        (\msg ( model, requests ) -> ( update msg model, Main.requestsFor model msg :: requests ))
        ( Fixtures.fresh, [] )
        msgs
        |> Tuple.second
        |> List.reverse


{-| Whether update's command for each message is one that does something, the
messages applied in order to a fresh page.
-}
sends : List Main.Msg -> List Bool
sends msgs =
    List.foldl
        (\msg ( model, sent ) ->
            let
                ( next, cmd ) =
                    Main.update msg model
            in
            ( next, (cmd /= Cmd.none) :: sent )
        )
        ( Fixtures.fresh, [] )
        msgs
        |> Tuple.second
        |> List.reverse


update : Main.Msg -> Main.Model -> Main.Model
update msg model =
    Main.update msg model |> Tuple.first


modelAfter : List Main.Msg -> Main.Model
modelAfter msgs =
    List.foldl update Fixtures.fresh msgs


after : List Main.Msg -> Query.Single Main.Msg
after msgs =
    viewing (modelAfter msgs)


viewing : Main.Model -> Query.Single Main.Msg
viewing model =
    Main.view model |> Query.fromHtml


loaded : List Board.Session -> Main.Msg
loaded sessions =
    Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "/home/ba", running = [], prefixes = [ "shop" ], units = [], sessions = sessions })


changed : List Board.Session -> Main.Msg
changed sessions =
    Main.BoardChanged Nothing { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "/home/ba", running = [], prefixes = [ "shop" ], units = [], sessions = sessions }


titled : String -> String -> Main.Msg
titled id title =
    Main.BeadTitled id (Ok (bead id title))


hover : String -> Main.Msg
hover id =
    Main.BeadHovered id shop { left = 0, bottom = 0 }


bead : String -> String -> Bead
bead id title =
    { id = id
    , title = title
    , status = "open"
    , description = Nothing
    , design = Nothing
    , acceptanceCriteria = Nothing
    , notes = Nothing
    , labels = []
    }


titleRequest : String -> Api.Request
titleRequest id =
    Api.beadRequest "page-1" id shop


shop : String
shop =
    "/home/ba/workspace/shop"


cardOf : String -> String -> String -> Board.Card
cardOf id source briefing =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | id = id, source = source, briefing = briefing, briefingDoc = RichText.fromText briefing }


stackOf : String -> String -> String -> Board.Session
stackOf session source briefing =
    { session = session, project = shop, cards = [ cardOf ("c-" ++ session) source briefing ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }


invoiceBriefing : String
invoiceBriefing =
    "Blocks the invoice endpoint and its tests.\nDone meanwhile: the mailer is stubbed."


invoiceFlow : Board.Session
invoiceFlow =
    stackOf "invoice-flow" "shop-42" invoiceBriefing


ormPost : Board.Session
ormPost =
    { session = "orm-post"
    , project = "/home/ba/workspace/blog"
    , cards = [ cardOf "c4" "Draft: Why I stopped using an ORM" "Blocks the outline." ]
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


twoSessionsOneSource : List Board.Session
twoSessionsOneSource =
    [ invoiceFlow, stackOf "refunds" "shop-42" invoiceBriefing ]


twoSources : Board.Session
twoSources =
    { session = "invoice-flow"
    , project = shop
    , cards = [ cardOf "c1" "shop-42" invoiceBriefing, cardOf "c2" "shop-43" invoiceBriefing ]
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


sixNumbers : List String
sixNumbers =
    [ "1", "2", "3", "4", "5", "6" ]


sixStacks : List Board.Session
sixStacks =
    List.map (\n -> stackOf ("s" ++ n) ("shop-" ++ n) "x") sixNumbers


{-| The one source of the session's stack.
-}
sourceOf : String -> Query.Single Main.Msg -> Query.Single Main.Msg
sourceOf session view =
    view
        |> Query.find
            [ attribute (Html.Attributes.attribute "data-piece" "stack")
            , Test.Html.Selector.containing [ exactText session ]
            ]
        |> Query.find [ part "source" ]


lineParts : Query.Single msg -> Query.Multiple msg
lineParts source =
    source
        |> Query.find [ part "source-line" ]
        |> Query.children []


{-| The source line reads the name alone, or the name, " · " and the first line.
-}
reads : String -> Maybe String -> Query.Single msg -> Expect.Expectation
reads name firstLine source =
    case firstLine of
        Just line ->
            lineParts source
                |> Expect.all
                    [ Query.count (Expect.equal 3)
                    , Query.index 0 >> Query.has [ part "source-name", exactText name ]
                    , Query.index 1 >> Query.has [ exactText " · " ]
                    , Query.index 2 >> Query.has [ part "first-line", exactText line ]
                    ]

        Nothing ->
            lineParts source
                |> Expect.all
                    [ Query.count (Expect.equal 1)
                    , Query.index 0 >> Query.has [ part "source-name", exactText name ]
                    ]


isOpen : Query.Single msg -> Expect.Expectation
isOpen source =
    source
        |> Query.findAll [ tag "details", openAttribute ]
        |> Query.count (Expect.equal 1)


isClosed : Query.Single msg -> Expect.Expectation
isClosed source =
    source
        |> Expect.all
            [ Query.has [ tag "details" ]
            , Query.hasNot [ openAttribute ]
            ]


openAttribute : Selector
openAttribute =
    attribute (Html.Attributes.attribute "open" "")


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
