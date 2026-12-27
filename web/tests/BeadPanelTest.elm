module BeadPanelTest exposing (suite)

import Api
import Bead exposing (Bead)
import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Main
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, containing, exactText, text)


suite : Test
suite =
    describe "the bead panel"
        [ linksInBoard
        , opening
        , arriving
        , closing
        , escape
        , outsideClicks
        , persistence
        ]


linksInBoard : Test
linksInBoard =
    describe "ids in the board"
        [ test "the ids of known prefixes in an ask are links and an unknown one is not" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Expect.all
                        [ Query.findAll [ part "bead-link" ] >> Query.count (Expect.equal 2)
                        , Query.has [ part "bead-link", exactText "sh-12" ]
                        , Query.has [ part "bead-link", exactText "bl-3.1" ]
                        , Query.hasNot [ part "bead-link", exactText "x-12" ]
                        , Query.has [ text "x-12" ]
                        ]
        , test "clicking an id of the ask's own project opens it with that project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Query.find [ part "bead-link", containing [ exactText "sh-12" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.BeadOpened "sh-12" "/work/shop")
        , test "clicking an id of another known project opens it with the ask's project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Query.find [ part "bead-link", containing [ exactText "bl-3.1" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.BeadOpened "bl-3.1" "/work/shop")
        , test "an id in an ask of the other session opens with that session's project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c2" ]
                    |> Query.find [ part "bead-link", containing [ exactText "sh-12" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.BeadOpened "sh-12" "/work/blog")
        , test "an id in a source's briefing opens with the session's project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ part "briefing", containingText "the cart, see" ]
                    |> Query.find [ part "bead-link", containing [ exactText "sh-7" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.BeadOpened "sh-7" "/work/shop")
        , test "a board with no prefixes has no links" <|
            \_ ->
                viewing (update (Main.BoardLoaded Nothing (Ok { linking | prefixes = [] })) Fixtures.fresh)
                    |> Query.hasNot [ part "bead-link" ]
        ]


opening : Test
opening =
    describe "BeadOpened"
        [ test "no panel is shown at first" <|
            \_ -> viewing withBoard |> Query.hasNot [ piece "bead-panel" ]
        , test "it shows the panel loading, with the id" <|
            \_ ->
                viewing (update (Main.BeadOpened "sh-12" "/work/shop") withBoard)
                    |> Query.find [ piece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ state "loading" ]
                        , Query.find [ part "id" ] >> Query.has [ exactText "sh-12" ]
                        ]
        , test "it asks for the bead with the page id and the project" <|
            \_ ->
                Main.requestsFor withBoard (Main.BeadOpened "sh-12" "/work/shop")
                    |> Expect.equal [ Api.beadRequest "page-1" "sh-12" "/work/shop" ]
        , test "opening another bead replaces the panel, loading again" <|
            \_ ->
                withBoard
                    |> update (Main.BeadOpened "sh-12" "/work/shop")
                    |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                    |> update (Main.BeadOpened "bl-3.1" "/work/shop")
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ piece "bead-panel" ] >> Query.count (Expect.equal 1)
                        , Query.find [ piece "bead-panel" ] >> Query.has [ state "loading" ]
                        , Query.find [ part "id" ] >> Query.has [ exactText "bl-3.1" ]
                        , Query.hasNot [ part "title" ]
                        ]
        , test "opening a bead leaves the card, its typed text and focus as they were" <|
            \_ ->
                withBoard
                    |> update (Main.CardFocused "c1")
                    |> update (Main.TypedChanged "c1" "maybe")
                    |> update (Main.BeadOpened "sh-12" "/work/shop")
                    |> Expect.all
                        [ focusOf >> Expect.equal (Just "c1")
                        , viewing >> Query.has [ cardId "c1" ]
                        ]
        ]


arriving : Test
arriving =
    describe "BeadLoaded"
        [ test "the bead shows its id, title, status and description" <|
            \_ ->
                opened
                    |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                    |> viewing
                    |> Query.find [ piece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "id" ] >> Query.has [ exactText "sh-12" ]
                        , Query.find [ part "title" ] >> Query.has [ exactText "Ship the cart" ]
                        , Query.find [ part "status" ] >> Query.has [ exactText "open" ]
                        , Query.find [ part "description" ] >> Query.has [ text "Carts are kept a day." ]
                        , Query.hasNot [ part "design" ]
                        , Query.hasNot [ part "acceptance-criteria" ]
                        , Query.hasNot [ part "notes" ]
                        ]
        , test "the fields the bead has are all shown" <|
            \_ ->
                opened
                    |> update
                        (Main.BeadLoaded "sh-12"
                            (Ok { shopBead | design = Just "Use a cookie.", acceptanceCriteria = Just "Survives a reload.", notes = Just "Asked Monday." })
                        )
                    |> viewing
                    |> Expect.all
                        [ Query.find [ part "design" ] >> Query.has [ text "Use a cookie." ]
                        , Query.find [ part "acceptance-criteria" ] >> Query.has [ text "Survives a reload." ]
                        , Query.find [ part "notes" ] >> Query.has [ text "Asked Monday." ]
                        ]
        , test "a bead whose fields are empty text shows no field element for them" <|
            \_ ->
                let
                    json : String
                    json =
                        """{"id":"sh-12","title":"Ship the cart","status":"open","description":"","design":"","acceptance_criteria":"","notes":""}"""
                in
                opened
                    |> update (Main.BeadLoaded "sh-12" (Decode.decodeString Bead.decoder json |> Result.mapError Decode.errorToString))
                    |> viewing
                    |> Query.find [ piece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.hasNot [ part "description" ]
                        , Query.hasNot [ part "design" ]
                        , Query.hasNot [ part "acceptance-criteria" ]
                        , Query.hasNot [ part "notes" ]
                        ]
        , test "the decoder reads empty text as a part the bead lacks" <|
            \_ ->
                """{"id":"sh-12","title":"Ship the cart","status":"open","description":"","design":"","acceptance_criteria":"","notes":""}"""
                    |> Decode.decodeString Bead.decoder
                    |> Expect.equal (Ok { shopBead | description = Nothing })
        , test "a page saved with an open bead that has no labels still shows the bead, without labels" <|
            \_ ->
                """{"page":"page-0","board":{"seq":1,"sessions":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":{"id":"sh-12","state":"shown","bead":{"id":"sh-12","title":"Ship the cart","status":"open"}}}"""
                    |> Decode.decodeString Main.modelDecoder
                    |> Result.map
                        (viewing
                            >> Query.find [ piece "bead-panel" ]
                            >> Expect.all
                                [ Query.find [ part "title" ] >> Query.has [ exactText "Ship the cart" ]
                                , Query.hasNot [ part "labels" ]
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the saved page did not decode")
        , test "an error shows the error text in the error state" <|
            \_ ->
                update (Main.BeadOpened "sh-99" "/work/shop") withBoard
                    |> update (Main.BeadLoaded "sh-99" (Err "sh-99 was not found in /work/shop"))
                    |> viewing
                    |> Query.find [ piece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ state "error" ]
                        , Query.find [ part "error" ] >> Query.has [ exactText "sh-99 was not found in /work/shop" ]
                        , Query.find [ part "id" ] >> Query.has [ exactText "sh-99" ]
                        ]
        , test "an error for a bead the panel does not wait for leaves the panel unchanged" <|
            \_ ->
                let
                    shown : Main.Model
                    shown =
                        update (Main.BeadOpened "sh-99" "/work/shop") withBoard
                            |> update (Main.BeadOpened "sh-12" "/work/shop")
                            |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                in
                shown
                    |> update (Main.BeadLoaded "sh-99" (Err "sh-99 was not found in /work/shop"))
                    |> viewing
                    |> Query.find [ piece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "id" ] >> Query.has [ exactText "sh-12" ]
                        , Query.find [ part "title" ] >> Query.has [ exactText "Ship the cart" ]
                        , Query.hasNot [ part "error" ]
                        ]
        , test "an error for a bead the panel still waits for does not replace a loading panel of another id" <|
            \_ ->
                opened
                    |> update (Main.BeadLoaded "sh-99" (Err "sh-99 was not found in /work/shop"))
                    |> viewing
                    |> Query.find [ piece "bead-panel" ]
                    |> Query.has [ state "loading" ]
        , test "a bead that arrives after the panel was closed shows nothing" <|
            \_ ->
                opened
                    |> update Main.BeadClosed
                    |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                    |> viewing
                    |> Query.hasNot [ piece "bead-panel" ]
        , test "an arrival sets off no request" <|
            \_ ->
                Main.requestsFor opened (Main.BeadLoaded "sh-12" (Ok shopBead)) |> Expect.equal []
        ]


closing : Test
closing =
    describe "BeadClosed"
        [ test "it removes the panel while loading" <|
            \_ -> opened |> update Main.BeadClosed |> viewing |> Query.hasNot [ piece "bead-panel" ]
        , test "it removes the panel when shown" <|
            \_ ->
                opened
                    |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                    |> update Main.BeadClosed
                    |> viewing
                    |> Query.hasNot [ piece "bead-panel" ]
        , test "it removes the panel in error" <|
            \_ ->
                opened
                    |> update (Main.BeadLoaded "sh-12" (Err "nope"))
                    |> update Main.BeadClosed
                    |> viewing
                    |> Query.hasNot [ piece "bead-panel" ]
        , test "the close button sends BeadClosed" <|
            \_ ->
                opened
                    |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                    |> viewing
                    |> Query.find [ piece "bead-panel" ]
                    |> Query.find [ part "close" ]
                    |> Event.simulate Event.click
                    |> Event.expect Main.BeadClosed
        , test "closing sets off no request" <|
            \_ -> Main.requestsFor opened Main.BeadClosed |> Expect.equal []
        , test "a new board while the panel is open leaves the panel" <|
            \_ ->
                opened
                    |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                    |> update (Main.BoardLoaded Nothing (Ok { linking | seq = 2 }))
                    |> viewing
                    |> Query.find [ piece "bead-panel" ]
                    |> Query.has [ state "shown" ]
        ]


escape : Test
escape =
    describe "EscapePressed"
        [ test "it closes the bead panel" <|
            \_ ->
                opened
                    |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                    |> update Main.EscapePressed
                    |> viewing
                    |> Query.hasNot [ piece "bead-panel" ]
        , test "it closes the bead panel in error" <|
            \_ ->
                opened
                    |> update (Main.BeadLoaded "sh-12" (Err "x"))
                    |> update Main.EscapePressed
                    |> viewing
                    |> Query.hasNot [ piece "bead-panel" ]
        , test "the focused card stays focused" <|
            \_ ->
                withBoard
                    |> update (Main.CardFocused "c1")
                    |> update (Main.BeadOpened "sh-12" "/work/shop")
                    |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                    |> update Main.EscapePressed
                    |> Expect.all
                        [ focusOf >> Expect.equal (Just "c1")
                        , viewing >> Query.has [ cardId "c1" ]
                        ]
        , test "with nothing open it changes nothing" <|
            \_ ->
                update Main.EscapePressed withBoard
                    |> Main.encodeModel
                    |> Expect.equal (Main.encodeModel withBoard)
        , test "it sets off no request" <|
            \_ -> Main.requestsFor opened Main.EscapePressed |> Expect.equal []
        ]


outsideClicks : Test
outsideClicks =
    describe "clicks outside the bead"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        List.foldl update withBoard row.msgs
                            |> Main.outsideClicksHeard
                            |> Expect.equal row.heard
            )
            [ { name = "with no bead open they are not listened for", msgs = [], heard = False }
            , { name = "while a bead is loading they are listened for", msgs = [ Main.BeadOpened "sh-12" "/work/shop" ], heard = True }
            , { name = "while a bead is shown they are listened for", msgs = [ Main.BeadOpened "sh-12" "/work/shop", Main.BeadLoaded "sh-12" (Ok shopBead) ], heard = True }
            , { name = "while a bead that could not be read is open they are listened for", msgs = [ Main.BeadOpened "sh-12" "/work/shop", Main.BeadLoaded "sh-12" (Err "nope") ], heard = True }
            , { name = "once the bead is closed they are no longer listened for", msgs = [ Main.BeadOpened "sh-12" "/work/shop", Main.BeadClosed ], heard = False }
            ]
        )


persistence : Test
persistence =
    describe "the panel in a report"
        [ test "encodeModel and modelDecoder bring back a loading panel" <|
            \_ -> roundTripView opened |> Query.has [ piece "bead-panel", state "loading" ]
        , test "encodeModel and modelDecoder bring back a shown panel with its fields" <|
            \_ ->
                roundTripView (opened |> update (Main.BeadLoaded "sh-12" (Ok shopBead)))
                    |> Query.find [ piece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "title" ] >> Query.has [ exactText "Ship the cart" ]
                        , Query.find [ part "description" ] >> Query.has [ text "Carts are kept a day." ]
                        ]
        , test "encodeModel and modelDecoder bring back an error panel with its text" <|
            \_ ->
                roundTripView (opened |> update (Main.BeadLoaded "sh-12" (Err "sh-12 was not found in /work/shop")))
                    |> Query.find [ piece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ state "error" ]
                        , Query.find [ part "error" ] >> Query.has [ exactText "sh-12 was not found in /work/shop" ]
                        ]
        , test "a model with no panel decodes with no panel" <|
            \_ -> roundTripView withBoard |> Query.hasNot [ piece "bead-panel" ]
        , test "the prefixes survive the round trip, so ids still link" <|
            \_ -> roundTripView withBoard |> Query.has [ part "bead-link", exactText "sh-12" ]
        , test "replaying the opening and the arrival recreates the open panel" <|
            \_ ->
                Main.restore
                    [ Main.BeadOpened "sh-12" "/work/shop", Main.BeadLoaded "sh-12" (Ok shopBead) ]
                    withBoard
                    |> viewing
                    |> Query.find [ piece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ state "shown" ]
                        , Query.find [ part "title" ] >> Query.has [ exactText "Ship the cart" ]
                        ]
        , test "replaying an opening, an arrival and a close leaves no panel" <|
            \_ ->
                Main.restore
                    [ Main.BeadOpened "sh-12" "/work/shop", Main.BeadLoaded "sh-12" (Ok shopBead), Main.BeadClosed ]
                    withBoard
                    |> viewing
                    |> Query.hasNot [ piece "bead-panel" ]
        , test "the messages of an opening are kept in the history" <|
            \_ ->
                opened
                    |> update (Main.BeadLoaded "sh-12" (Ok shopBead))
                    |> update Main.EscapePressed
                    |> Main.messages
                    |> List.drop 1
                    |> Expect.equal [ Main.BeadOpened "sh-12" "/work/shop", Main.BeadLoaded "sh-12" (Ok shopBead), Main.EscapePressed ]
        ]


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
    , prefixes = [ "bl", "sh" ]
    , units = []
    , sessions =
        [ { session = "s1"
          , project = "/work/shop"
          , cards =
                [ { card
                    | id = "c1"
                    , briefingDoc = RichText.fromText "the cart, see sh-7"
                    , question = "Does sh-12 need the flag from bl-3.1, or does x-12 cover it?"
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
        , { session = "s2"
          , project = "/work/blog"
          , cards = [ { card | id = "c2", source = "story-2", briefingDoc = RichText.fromText "the blog", question = "Which title? sh-12 has a hint" } ]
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


card : Board.Card
card =
    Fixtures.card


withBoard : Main.Model
withBoard =
    update (Main.BoardLoaded Nothing (Ok linking)) Fixtures.fresh


opened : Main.Model
opened =
    update (Main.BeadOpened "sh-12" "/work/shop") withBoard


shopBead : Bead
shopBead =
    { id = "sh-12"
    , title = "Ship the cart"
    , status = "open"
    , description = Just "Carts are kept a day."
    , design = Nothing
    , acceptanceCriteria = Nothing
    , notes = Nothing
    , labels = []
    }


update : Main.Msg -> Main.Model -> Main.Model
update msg m =
    Main.update msg m |> Tuple.first


viewing : Main.Model -> Query.Single Main.Msg
viewing m =
    Main.view m |> Query.fromHtml


roundTripView : Main.Model -> Query.Single Main.Msg
roundTripView m =
    Decode.decodeValue Main.modelDecoder (Main.encodeModel m)
        |> Result.withDefault Fixtures.fresh
        |> viewing


focusOf : Main.Model -> Maybe String
focusOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


cardId : String -> Test.Html.Selector.Selector
cardId name =
    Test.Html.Selector.id ("card-" ++ name)


containingText : String -> Test.Html.Selector.Selector
containingText s =
    Test.Html.Selector.containing [ text s ]


piece : String -> Test.Html.Selector.Selector
piece name =
    attribute (Html.Attributes.attribute "data-piece" name)


state : String -> Test.Html.Selector.Selector
state name =
    attribute (Html.Attributes.attribute "data-state" name)


part : String -> Test.Html.Selector.Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
