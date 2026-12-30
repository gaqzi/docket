module Threads.SourceLineTest exposing (suite)

{-| The line under a stack: a source, its bead title, and its briefing's first
line, with the rest, which the owner can fold; and when the page asks for the titles.
-}

import Connection.Requests as Requests
import Dict
import Expect
import Fixtures exposing (emptyBoard, emptySession)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.ReportStep as ReportStep
import Kit.RichText as RichText
import Main
import Page.BeadTitles as BeadTitles
import Page.Page as Page
import State.Snapshot as Snapshot
import State.Snapshot.Bead exposing (Bead)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, tag, text)
import TestPage exposing (apply, flags, update, viewing)
import TestQuery exposing (dataPart, openAttribute)
import Threads.Threads as Threads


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
        [ test "a source that is a bead shows its title and its whole briefing from the start" <|
            \_ ->
                viewingAfter [ loaded [ invoiceFlow ], titled "shop-42" "Pay by invoice" ]
                    |> sourceOf "invoice-flow"
                    |> Expect.all
                        [ reads "shop-42: Pay by invoice" (Just "Blocks the invoice endpoint and its tests.")
                        , isOpen
                        , Query.find [ dataPart "rest" ] >> Query.has [ text "Done meanwhile: the mailer is stubbed." ]
                        ]
        , test "a briefing the owner folded stays folded when a thread under it is answered" <|
            \_ ->
                viewingAfter [ loaded [ invoiceFlow ], fold "invoice-flow" "c-invoice-flow", Page.ThreadsMsg (Threads.AnswerPressed "c1" "yes") ]
                    |> sourceOf "invoice-flow"
                    |> Expect.all
                        [ isClosed
                        , reads "shop-42" (Just "Blocks the invoice endpoint and its tests.")
                        ]
        , test "a source that is no bead shows its text and the briefing's first line" <|
            \_ ->
                viewingAfter [ loaded [ ormPost ] ]
                    |> sourceOf "orm-post"
                    |> reads "Draft: Why I stopped using an ORM" (Just "Blocks the outline.")
        , test "a bead whose title cannot be fetched shows its id alone" <|
            \_ ->
                viewingAfter [ loaded [ invoiceFlow ], Page.BeadTitlesMsg (BeadTitles.BeadTitled "shop-42" (Err "shop-42 was not found")) ]
                    |> sourceOf "invoice-flow"
                    |> reads "shop-42" (Just "Blocks the invoice endpoint and its tests.")
        , test "a bead whose title is on its way shows its id alone" <|
            \_ ->
                viewingAfter [ loaded [ invoiceFlow ] ]
                    |> sourceOf "invoice-flow"
                    |> reads "shop-42" (Just "Blocks the invoice endpoint and its tests.")
        , test "the owner opens a folded briefing again" <|
            \_ ->
                viewingAfter [ loaded [ invoiceFlow ], fold "invoice-flow" "c-invoice-flow", unfold "invoice-flow" "c-invoice-flow" ]
                    |> sourceOf "invoice-flow"
                    |> isOpen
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
                viewingAfter (loaded sixStacks :: List.map (\n -> titled ("shop-" ++ n) ("Title " ++ n)) sixNumbers)
                    |> Query.findAll [ dataPart "source-name" ]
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
    describe "which briefings are folded"
        [ test "toggling the drawn briefing sends its session, set and state" <|
            \_ ->
                viewingAfter [ loaded [ invoiceFlow ] ]
                    |> sourceOf "invoice-flow"
                    |> Query.find [ dataPart "briefing" ]
                    |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool False ) ] ) ]))
                    |> Event.expect (fold "invoice-flow" "c-invoice-flow")
        , test "folding one source's briefing leaves the same source of another session open, also on a page saved before sets were kept" <|
            \_ ->
                modelAfter [ loaded twoSessionsOneSource ]
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.dict Decode.value)
                    |> Result.map
                        (Dict.insert "layout" (json """[{"project":"/home/ba/workspace/shop","stacks":[{"session":"invoice-flow","groups":[{"source":"shop-42","ids":["c-invoice-flow"]}]},{"session":"refunds","groups":[{"source":"shop-42","ids":["c-refunds"]}]}]}]""")
                            >> Encode.dict identity identity
                        )
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map (foldDrawn "invoice-flow" >> viewing >> sourceOf "refunds" >> isOpen)
                    |> Result.withDefault (Expect.fail "the saved page did not decode")
        , test "folding one source's briefing leaves another source of the session open" <|
            \_ ->
                viewingAfter [ loaded [ twoSources ], fold "invoice-flow" "c1" ]
                    |> Query.findAll [ dataPart "briefing" ]
                    |> Query.index 1
                    |> Query.has [ tag "details", openAttribute ]
        , test "toggling a briefing asks nothing" <|
            \_ ->
                Main.requestsFor (modelAfter [ loaded [ invoiceFlow ] ]) (fold "invoice-flow" "c-invoice-flow")
                    |> Expect.equal []
        , describe "as a step of a report"
            (List.map
                (\( name, ( before, msg ), want ) ->
                    test name <|
                        \_ ->
                            Main.reportStep (modelAfter before) msg
                                |> Expect.equal want
                )
                [ ( "the toggle of a briefing that is drawn open is none", ( [ loaded [ invoiceFlow ] ], unfold "invoice-flow" "c-invoice-flow" ), ReportStep.Unlisted "BriefingToggled" )
                , ( "folding a briefing is one", ( [ loaded [ invoiceFlow ] ], fold "invoice-flow" "c-invoice-flow" ), ReportStep.Listed "BriefingToggled" )
                , ( "opening a folded briefing is one", ( [ loaded [ invoiceFlow ], fold "invoice-flow" "c-invoice-flow" ], unfold "invoice-flow" "c-invoice-flow" ), ReportStep.Listed "BriefingToggled" )
                ]
            )
        , test "folding a BriefingToggled message into a fresh page folds the briefing" <|
            \_ ->
                Main.restore [ loaded [ invoiceFlow ], fold "invoice-flow" "c-invoice-flow" ] TestPage.fresh
                    |> viewing
                    |> sourceOf "invoice-flow"
                    |> isClosed
        , test "a page saved with a briefing folded opens with it folded and the others open" <|
            \_ ->
                modelAfter [ loaded [ twoSources ], fold "invoice-flow" "c1" ]
                    |> Page.encodeModel
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map
                        (viewing
                            >> Query.findAll [ dataPart "briefing" ]
                            >> Expect.all [ Query.index 0 >> isClosed, Query.index 1 >> Query.has [ tag "details", openAttribute ] ]
                        )
                    |> Result.withDefault (Expect.fail "the encoded model did not decode")
        , test "a page saved when the open briefings were kept opens with every briefing open" <|
            \_ ->
                modelAfter [ loaded [ invoiceFlow ] ]
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.dict Decode.value)
                    |> Result.map
                        (Dict.insert "layout" (json """[{"project":"/home/ba/workspace/shop","stacks":[{"session":"invoice-flow","groups":[{"source":"shop-42","ids":["c-invoice-flow"]}]}]}]""")
                            >> Dict.insert "openBriefings" (json """[{"session":"invoice-flow","source":"shop-42"}]""")
                            >> Encode.dict identity identity
                        )
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map (viewing >> sourceOf "invoice-flow" >> isOpen)
                    |> Result.withDefault (Expect.fail "the saved page did not decode")
        ]


json : String -> Encode.Value
json =
    Decode.decodeString Decode.value >> Result.withDefault Encode.null


{-| The page after the owner folds the briefing the session's stack draws.
-}
foldDrawn : String -> Page.Model -> Page.Model
foldDrawn session model =
    viewing model
        |> sourceOf session
        |> Query.find [ dataPart "briefing" ]
        |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool False ) ] ) ]))
        |> Event.toResult
        |> Result.map (\msg -> apply [ msg ] model)
        |> Result.withDefault model


fold : String -> String -> Page.Msg
fold session set =
    Page.ThreadsMsg (Threads.BriefingToggled session set False)


unfold : String -> String -> Page.Msg
unfold session set =
    Page.ThreadsMsg (Threads.BriefingToggled session set True)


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
                    [ TestPage.boardLoaded { emptyBoard | home = "/home/ba", sessions = [ invoiceFlow ] }
                    , TestPage.boardChanged { emptyBoard | seq = 2, home = "/home/ba", prefixes = [ "shop" ] }
                    ]
                    |> Expect.equal [ [], [ titleRequest "shop-42" ] ]
        , test "a page restored from a report asks for a title whose reply the report does not hold" <|
            \_ ->
                let
                    restoring : Page.Model
                    restoring =
                        Main.init { flags | page = "page-1", report = Just "r1" } |> Tuple.first

                    saved : Maybe Page.Model
                    saved =
                        modelAfter [ loaded [ invoiceFlow ] ]
                            |> Page.encodeModel
                            |> Decode.decodeValue Page.modelDecoder
                            |> Result.toMaybe

                    restored : Page.Model
                    restored =
                        update (Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = saved })) restoring
                in
                Main.requestsFor restored (changed [])
                    |> Expect.equal [ titleRequest "shop-42" ]
        , test "titles are asked in the order the page draws the sources, a project's stacks together" <|
            \_ ->
                asked
                    [ loaded
                        [ stackOf "a" "shop-1" "x"
                        , { emptySession | session = "b", project = "/home/ba/workspace/blog", cards = [ cardOf "cb" "shop-2" "x" ] }
                        , stackOf "c" "shop-3" "x"
                        ]
                    , titled "shop-1" "One"
                    , titled "shop-3" "Three"
                    ]
                    |> Expect.equal
                        [ [ titleRequest "shop-1" ]
                        , [ titleRequest "shop-3" ]
                        , [ Requests.beadRequest "page-1" "shop-2" "/home/ba/workspace/blog" ]
                        ]
        , test "a source with no card left to draw is not asked" <|
            \_ ->
                let
                    card : Snapshot.Card
                    card =
                        cardOf "c1" "shop-1" "x"
                in
                asked [ loaded [ { emptySession | session = "a", project = shop, cards = [ { card | status = Snapshot.Sent } ] } ] ]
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
                    , Page.BeadTitlesMsg (BeadTitles.BeadTitled "shop-1" (Err "too many beads are being read, try again"))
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
                    msgs : List Page.Msg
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
                asked [ loaded [ invoiceFlow ], Page.BeadTitlesMsg (BeadTitles.BeadTitled "shop-42" (Err "nope")), hover "shop-42" ]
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


beadSource : ( String, String, List Requests.Request ) -> Test
beadSource ( name, source, requests ) =
    test name <|
        \_ ->
            asked [ loaded [ stackOf "a" source "x" ] ]
                |> Expect.equal [ requests ]


{-| What each message asks for, the messages applied in order to a fresh page.
-}
asked : List Page.Msg -> List (List Requests.Request)
asked msgs =
    List.foldl
        (\msg ( model, requests ) -> ( update msg model, Main.requestsFor model msg :: requests ))
        ( TestPage.fresh, [] )
        msgs
        |> Tuple.second
        |> List.reverse


{-| Whether update's command for each message is one that does something, the
messages applied in order to a fresh page.
-}
sends : List Page.Msg -> List Bool
sends msgs =
    List.foldl
        (\msg ( model, sent ) ->
            let
                ( next, cmd ) =
                    Main.update msg model
            in
            ( next, (cmd /= Cmd.none) :: sent )
        )
        ( TestPage.fresh, [] )
        msgs
        |> Tuple.second
        |> List.reverse


modelAfter : List Page.Msg -> Page.Model
modelAfter msgs =
    apply msgs TestPage.fresh


viewingAfter : List Page.Msg -> Query.Single Page.Msg
viewingAfter msgs =
    viewing (modelAfter msgs)


loaded : List Snapshot.Session -> Page.Msg
loaded sessions =
    TestPage.boardLoaded { emptyBoard | home = "/home/ba", prefixes = [ "shop" ], sessions = sessions }


changed : List Snapshot.Session -> Page.Msg
changed sessions =
    TestPage.boardChanged { emptyBoard | seq = 2, home = "/home/ba", prefixes = [ "shop" ], sessions = sessions }


titled : String -> String -> Page.Msg
titled id title =
    Page.BeadTitlesMsg (BeadTitles.BeadTitled id (Ok (bead id title)))


hover : String -> Page.Msg
hover id =
    Page.BeadTitlesMsg (BeadTitles.BeadHovered id shop { left = 0, bottom = 0 })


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


titleRequest : String -> Requests.Request
titleRequest id =
    Requests.beadRequest "page-1" id shop


shop : String
shop =
    "/home/ba/workspace/shop"


cardOf : String -> String -> String -> Snapshot.Card
cardOf id source briefing =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card | id = id, source = source, briefing = briefing, briefingDoc = RichText.fromText briefing }


stackOf : String -> String -> String -> Snapshot.Session
stackOf session source briefing =
    { emptySession | session = session, project = shop, cards = [ cardOf ("c-" ++ session) source briefing ] }


invoiceBriefing : String
invoiceBriefing =
    "Blocks the invoice endpoint and its tests.\nDone meanwhile: the mailer is stubbed."


invoiceFlow : Snapshot.Session
invoiceFlow =
    stackOf "invoice-flow" "shop-42" invoiceBriefing


ormPost : Snapshot.Session
ormPost =
    { emptySession
        | session = "orm-post"
        , project = "/home/ba/workspace/blog"
        , cards = [ cardOf "c4" "Draft: Why I stopped using an ORM" "Blocks the outline." ]
    }


twoSessionsOneSource : List Snapshot.Session
twoSessionsOneSource =
    [ invoiceFlow, stackOf "refunds" "shop-42" invoiceBriefing ]


twoSources : Snapshot.Session
twoSources =
    { emptySession
        | session = "invoice-flow"
        , project = shop
        , cards = [ cardOf "c1" "shop-42" invoiceBriefing, cardOf "c2" "shop-43" invoiceBriefing ]
    }


sixNumbers : List String
sixNumbers =
    [ "1", "2", "3", "4", "5", "6" ]


sixStacks : List Snapshot.Session
sixStacks =
    List.map (\n -> stackOf ("s" ++ n) ("shop-" ++ n) "x") sixNumbers


{-| The one source of the session's stack.
-}
sourceOf : String -> Query.Single Page.Msg -> Query.Single Page.Msg
sourceOf session view =
    view
        |> Query.find
            [ attribute (Html.Attributes.attribute "data-piece" "stack")
            , Test.Html.Selector.containing [ exactText session ]
            ]
        |> Query.find [ dataPart "source" ]


lineParts : Query.Single msg -> Query.Multiple msg
lineParts source =
    source
        |> Query.find [ dataPart "source-line" ]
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
                    , Query.index 0 >> Query.has [ dataPart "source-name", exactText name ]
                    , Query.index 1 >> Query.has [ exactText " · " ]
                    , Query.index 2 >> Query.has [ dataPart "first-line", exactText line ]
                    ]

        Nothing ->
            lineParts source
                |> Expect.all
                    [ Query.count (Expect.equal 1)
                    , Query.index 0 >> Query.has [ dataPart "source-name", exactText name ]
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
