module Sessions.IdleFixtures exposing (eachAbout, headersMarked, idleAbout, idleAt, idleBoard, idleFlagged, idleInTwo, idleRunning, idleStart, idleWith, idleWorkLine, nothingAbout, statusReads, unitEnterEvent, workTabReads)

import Connection.SnapshotReads as SnapshotReads
import Expect
import Fixtures exposing (emptyBoard)
import Html.Attributes
import Json.Encode as Encode
import Kit.RichText as RichText
import Page.Page as Page
import State.Snapshot as Snapshot
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText)
import TestPage exposing (apply, viewing)
import TestQuery exposing (Child(..), childrenAre, dataPart, dataPiece)
import Threads.ThreadsFixtures exposing (onWork)
import Time


unitEnterEvent : Encode.Value
unitEnterEvent =
    Encode.object
        [ ( "target"
          , Encode.object
                [ ( "offsetLeft", Encode.float 10 )
                , ( "offsetTop", Encode.float 20 )
                , ( "offsetHeight", Encode.float 16 )
                ]
          )
        ]


{-| This time of day, UTC, on 25 December, the day of the page's last reply.
-}
idleAt : Int -> Int -> Time.Posix
idleAt hour minute =
    Time.millisToPosix (1798156800000 + (hour * 60 + minute) * 60000)


idleRunning : Snapshot.Running
idleRunning =
    let
        base : Snapshot.Running
        base =
            Fixtures.running "s1"
    in
    { base | name = "Fix fonts", project = "shop", takesMessages = True }


idleFlagged : Snapshot.Session
idleFlagged =
    let
        base : Snapshot.Session
        base =
            Fixtures.session []
    in
    { base
        | project = "/w/shop"
        , name = Just "Fix fonts"
        , idleSince = Just (idleAt 10 42)
        , lastPrompt = Just "Make the headings smaller"
        , lastMessageDoc = [ RichText.Paragraph [ RichText.Text "Done: the headings are ", RichText.Strong [ RichText.Text "20 px" ], RichText.Text " now." ] ]
    }


idleBoard : Int -> List Snapshot.Running -> List Snapshot.Session -> List Snapshot.Unit -> Page.Msg
idleBoard seq running sessions units =
    TestPage.boardLoaded { emptyBoard | seq = seq, running = running, units = units, sessions = sessions }


idleWith : List Snapshot.Running -> List Snapshot.Session -> Page.Model
idleWith running sessions =
    apply [ idleBoard 1 running sessions [], Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix 1798207140000)) ] onWork


idleStart : Page.Model
idleStart =
    idleWith [ idleRunning ] [ idleFlagged ]


{-| s1 with a unit, and so a line, in each of two projects.
-}
idleInTwo : Page.Model
idleInTwo =
    apply [ idleBoard 1 [ idleRunning ] [ idleFlagged ] [ Fixtures.unitIn "docket" "s1" "dk-1", Fixtures.unitIn "shop" "s1" "dk-2" ] ] onWork


idleWorkLine : Page.Model -> Query.Single Page.Msg
idleWorkLine =
    viewing >> Query.find [ dataPiece "work-session" ]


idleAbout : Page.Model -> Query.Single Page.Msg
idleAbout =
    idleWorkLine >> Query.find [ dataPart "about" ]


{-| There are this many lines' about elements, and each passes.
-}
eachAbout : Int -> (Query.Single Page.Msg -> Expect.Expectation) -> Page.Model -> Expect.Expectation
eachAbout count want =
    viewing
        >> Query.findAll [ dataPart "about" ]
        >> Expect.all
            (Query.count (Expect.equal count)
                :: List.map (\index -> Query.index index >> want) (List.range 0 (count - 1))
            )


nothingAbout : Page.Model -> Expect.Expectation
nothingAbout =
    idleAbout >> childrenAre (List.repeat 6 Empty)


statusReads : String -> Bool -> Page.Model -> Expect.Expectation
statusReads words marked =
    idleWorkLine
        >> Query.find [ dataPart "status" ]
        >> Expect.all [ Query.has [ exactText words ], markedAs marked ]


markedAs : Bool -> Query.Single Page.Msg -> Expect.Expectation
markedAs marked =
    if marked then
        Query.has [ attribute (Html.Attributes.attribute "data-marked" "true") ]

    else
        Query.hasNot [ attribute (Html.Attributes.attribute "data-marked" "true") ]


headersMarked : List String -> Page.Model -> Expect.Expectation
headersMarked want =
    viewing
        >> Query.findAll [ dataPart "header" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length want))
                :: List.indexedMap
                    (\index marked -> Query.index index >> Query.has [ attribute (Html.Attributes.attribute "data-blocked" marked) ])
                    want
            )


workTabReads : String -> Page.Model -> Expect.Expectation
workTabReads words =
    viewing
        >> Query.find [ dataPiece "tabs" ]
        >> Query.find [ attribute (Html.Attributes.href "/work") ]
        >> Query.has [ exactText words ]
