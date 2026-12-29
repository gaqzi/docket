module Backlog.BacklogFixtures exposing (Follower(..), Line(..), Section(..), alphaProject, ariaExpanded, backlogArrives, backlogJson, backlogOf, backlogRead, betaProject, busyBoard, drawnAs, epic, followsTitle, icon, inSection, install, item, keydown, labelled, listing, listingProjects, loaded, markedReady, nameLineReads, opened, phoneApp, pressJ, pressKey, ready, reportArrives, requested, restoring, toggleAlpha, under, without)

import Backlog.BacklogSection as BacklogSection
import Expect
import Fixtures exposing (emptyBacklog, emptyItem, emptyProject, emptyUnit)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import Page.PageKeys as PageKeys
import State.Snapshot as Snapshot
import State.Snapshot.Backlog as Backlog
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, class, containing, exactText, tag)
import TestPage exposing (flags, update)
import TestQuery exposing (dataPart, dataPiece)


opened : String -> Maybe String -> Page.Model
opened view unsent =
    Main.init { flags | view = view, unsent = unsent } |> Tuple.first


loaded : Page.Model
loaded =
    update backlogArrives (opened "backlog" Nothing)


{-| The backlog page after a read listing these beads in the project alpha.
-}
listing : List Backlog.Item -> Page.Model
listing beads =
    update
        (Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Ok { emptyBacklog | projects = [ { emptyProject | project = "/w/alpha", name = "alpha", beads = beads } ] })))
        (opened "backlog" Nothing)


toggleAlpha : Page.Msg
toggleAlpha =
    Page.BacklogSectionMsg (BacklogSection.BacklogProjectToggled "/w/alpha")


{-| A project of /w a session can be started in, with two beads and a ready epic.
-}
alphaProject : Backlog.Project
alphaProject =
    { emptyProject
        | project = "/w/alpha"
        , name = "alpha"
        , startAs = Just "alpha"
        , beads = [ item "al-1" 1, item "al-2" 2, ready (epic "al-3" "Sync" 1) ]
    }


betaProject : Backlog.Project
betaProject =
    { alphaProject | project = "/w/beta", name = "beta", startAs = Just "beta", beads = [ item "be-1" 1 ] }


backlogOf : List Backlog.Project -> Page.Msg
backlogOf projects =
    Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Ok { emptyBacklog | workspace = "/w", projects = projects }))


listingProjects : List Backlog.Project -> Page.Model
listingProjects projects =
    update (backlogOf projects) (opened "backlog" Nothing)


inSection : Int -> Query.Single msg -> Query.Single msg
inSection index =
    Query.findAll [ dataPiece "backlog-project" ] >> Query.index index


ariaExpanded : String -> Selector
ariaExpanded value =
    attribute (Html.Attributes.attribute "aria-expanded" value)


{-| A project's name line: a button holding the mark, the name and the count.
-}
nameLineReads : String -> String -> String -> String -> Query.Single msg -> Expect.Expectation
nameLineReads mark expanded name count =
    Query.find [ tag "button", dataPart "header" ]
        >> Expect.all
            [ Query.has [ ariaExpanded expanded, attribute (Html.Attributes.type_ "button") ]
            , Query.children [] >> Query.count (Expect.equal 3)
            , Query.children [] >> Query.index 0 >> Query.has [ exactText mark ]
            , Query.children [] >> Query.index 1 >> Query.has [ dataPart "name", exactText name ]
            , Query.children [] >> Query.index 2 >> Query.has [ dataPart "count", exactText count ]
            ]


item : String -> Int -> Backlog.Item
item beadId priority =
    { emptyItem
        | id = beadId
        , title = "Fix the login"
        , status = "open"
        , priority = priority
        , labels = []
        , ready = False
    }


epic : String -> String -> Int -> Backlog.Item
epic beadId title priority =
    let
        base : Backlog.Item
        base =
            item beadId priority
    in
    { base | title = title, kind = "epic" }


under : String -> Backlog.Item -> Backlog.Item
under parent child =
    { child | parent = Just parent }


ready : Backlog.Item -> Backlog.Item
ready bead =
    { bead | ready = True }


labelled : List String -> Backlog.Item -> Backlog.Item
labelled labels bead =
    { bead | labels = labels }


{-| What a line draws after its title.
-}
type Follower
    = Ready
    | Tag String
    | Status
    | Progress
    | SessionButton String
    | Priority


{-| After the checkbox, type, id and title, the line holds these and nothing
else, for a bead at priority 1.
-}
followsTitle : List Follower -> Query.Single msg -> Expect.Expectation
followsTitle followers line =
    let
        isTag : Follower -> Bool
        isTag follower =
            case follower of
                Tag _ ->
                    True

                _ ->
                    False
    in
    Expect.all
        ((\_ -> line |> Query.children [] |> Query.count (Expect.equal (4 + List.length followers)))
            :: (\_ -> line |> Query.findAll [ class "bead-tag" ] |> Query.count (Expect.equal (List.length (List.filter isTag followers))))
            :: List.indexedMap
                (\index follower _ -> line |> Query.children [] |> Query.index (4 + index) |> Query.has (drawnFollower follower))
                followers
        )
        ()


drawnFollower : Follower -> List Selector
drawnFollower follower =
    case follower of
        Ready ->
            [ dataPart "ready", exactText "ready" ]

        Tag label ->
            [ tag "span", dataPart "label", class "bead-tag", exactText label ]

        Status ->
            [ dataPart "status", exactText "open" ]

        Progress ->
            [ dataPart "status", exactText "in_progress" ]

        SessionButton label ->
            [ tag "button", dataPart "session", attribute (Html.Attributes.attribute "aria-label" (label ++ ", on the Work tab")), exactText label ]

        Priority ->
            [ dataPart "priority", exactText "P1" ]


{-| The element carries this many "ready" marks, each a span reading "ready".
-}
markedReady : Int -> Query.Single msg -> Expect.Expectation
markedReady marks =
    Expect.all
        [ Query.findAll [ dataPart "ready" ] >> Query.count (Expect.equal marks)
        , Query.findAll [ tag "span", dataPart "ready", containing [ exactText "ready" ] ] >> Query.count (Expect.equal marks)
        ]


phoneApp : Backlog.Item
phoneApp =
    epic "al-e" "Phone app" 1


install : Backlog.Item
install =
    item "al-e.1" 2 |> under "al-e"


icon : Backlog.Item
icon =
    item "al-e.1.1" 0 |> under "al-e.1"


{-| A group as drawn: the beads that await use, under a heading that counts them,
the beads under no epic, or a level 0 epic as the one item
of a list, with the lines below it, so that a line's list depth is its level + 1.
-}
type Section
    = AwaitingUse String (List String)
    | NoEpic (List Line)
    | Headed String (List Line)
    | HeadedReading String String


{-| A listed line with the lines below it: a bead's row, or an epic's heading,
which with no bead below it can read how many await use.
-}
type Line
    = Bead String (List Line)
    | Epic String (List Line)
    | EpicReading String String


{-| The page's groups in order, each line nested as deep as its level.
-}
drawnAs : List Section -> Query.Single msg -> Expect.Expectation
drawnAs sections page =
    let
        drawn : Query.Multiple msg
        drawn =
            Query.findAll [ dataPart "group" ] page
    in
    Expect.all
        ((\_ -> drawn |> Query.count (Expect.equal (List.length sections)))
            :: List.indexedMap
                (\index section _ -> drawn |> Query.index index |> sectionReads section)
                sections
        )
        ()


sectionReads : Section -> Query.Single msg -> Expect.Expectation
sectionReads section =
    case section of
        AwaitingUse heading beadIds ->
            headedBy heading (List.map (\beadId -> Bead beadId []) beadIds)

        NoEpic lines ->
            headedBy "No epic" lines

        Headed epicId lines ->
            standsAlone (Epic epicId lines)

        HeadedReading epicId sentence ->
            standsAlone (EpicReading epicId sentence)


standsAlone : Line -> Query.Single msg -> Expect.Expectation
standsAlone line =
    Expect.all
        [ Query.children [] >> Query.count (Expect.equal 1)
        , Query.children [ tag "ul" ] >> Query.count (Expect.equal 1)
        , Query.children [ belowMark ] >> Query.count (Expect.equal 0)
        , Query.children [] >> Query.index 0 >> listReads [ line ]
        ]


headedBy : String -> List Line -> Query.Single msg -> Expect.Expectation
headedBy heading lines =
    Expect.all
        [ Query.children [] >> Query.count (Expect.equal 2)
        , Query.children [] >> Query.index 0 >> Query.has [ tag "h3", dataPart "heading", exactText heading ]
        , Query.children [ belowMark ] >> Query.count (Expect.equal 0)
        , Query.children [] >> Query.index 1 >> listReads lines
        ]


headingReads : String -> Query.Single msg -> Expect.Expectation
headingReads epicId =
    Expect.all
        [ Query.has [ tag "h3", dataPart "heading" ]
        , Query.find [ dataPart "id" ] >> Query.has [ exactText epicId ]
        ]


{-| A bead's row holds one id: its children's rows are not in it.
-}
rowHolds : String -> Query.Single msg -> Expect.Expectation
rowHolds beadId =
    Expect.all
        [ Query.has [ dataPart "bead" ]
        , Query.findAll [ dataPart "id" ] >> Query.count (Expect.equal 1)
        , Query.find [ dataPart "id" ] >> Query.has [ exactText beadId ]
        ]


{-| What stands one level in from an epic or a bead with children.
-}
belowReads : List Line -> Query.Single msg -> Expect.Expectation
belowReads lines =
    if List.isEmpty lines then
        Query.has [ tag "p", belowMark, exactText "No unclosed beads" ]

    else
        Expect.all [ Query.has [ belowMark ], listReads lines ]


listReads : List Line -> Query.Single msg -> Expect.Expectation
listReads lines list =
    Expect.all
        ((\_ -> list |> Query.has [ tag "ul" ])
            :: (\_ -> list |> Query.children [] |> Query.count (Expect.equal (List.length lines)))
            :: List.indexedMap
                (\index line _ -> list |> Query.children [ tag "li" ] |> Query.index index |> lineReads line)
                lines
        )
        ()


lineReads : Line -> Query.Single msg -> Expect.Expectation
lineReads line =
    case line of
        Bead beadId [] ->
            Expect.all
                [ Query.children [] >> Query.count (Expect.equal 1)
                , Query.children [] >> Query.index 0 >> rowHolds beadId
                ]

        Bead beadId lines ->
            Expect.all
                [ Query.children [] >> Query.count (Expect.equal 2)
                , Query.children [] >> Query.index 0 >> rowHolds beadId
                , Query.children [] >> Query.index 1 >> belowReads lines
                ]

        Epic epicId lines ->
            Expect.all
                [ Query.children [] >> Query.count (Expect.equal 2)
                , Query.children [] >> Query.index 0 >> headingReads epicId
                , Query.children [] >> Query.index 1 >> belowReads lines
                ]

        EpicReading epicId sentence ->
            Expect.all
                [ Query.children [] >> Query.count (Expect.equal 2)
                , Query.children [] >> Query.index 0 >> headingReads epicId
                , Query.children [] >> Query.index 1 >> Query.has [ tag "p", belowMark, exactText sentence ]
                ]


pressJ : Page.Model -> Page.Model
pressJ =
    pressKey "j"


pressKey : String -> Page.Model -> Page.Model
pressKey key model =
    Decode.decodeValue (PageKeys.cardKeyDecoder model) (keydown key)
        |> Result.map (\msg -> update msg model)
        |> Result.withDefault model


{-| A page loading the report r1.
-}
restoring : Page.Model
restoring =
    Main.init { flags | page = "page-2", report = Just "r1" } |> Tuple.first


{-| The arrival of a report filed from this page.
-}
reportArrives : Page.Model -> Page.Msg
reportArrives filed =
    Page.ReportLoaded
        (Ok
            { messages = []
            , scroll = { x = 0, y = 0 }
            , model = Decode.decodeValue Page.modelDecoder (Page.encodeModel filed) |> Result.toMaybe
            }
        )


backlogArrives : Page.Msg
backlogArrives =
    backlogRead backlogJson


backlogRead : String -> Page.Msg
backlogRead json =
    Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Decode.decodeString Backlog.decoder json |> Result.mapError Decode.errorToString))


backlogJson : String
backlogJson =
    """{"projects":[
        {"project":"/w/alpha","name":"alpha","beads":[
            {"id":"al-2","title":"Pick a font","status":"in_progress","priority":2,"type":"task","labels":[],"ready":false},
            {"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","parent":"al-9","labels":["ui"],"ready":false}
        ]},
        {"project":"/w/beta","name":"beta","beads":[]}
    ]}"""


busyBoard : Snapshot.Snapshot
busyBoard =
    let
        base : Snapshot.Snapshot
        base =
            Fixtures.board
    in
    { base
        | units =
            [ { emptyUnit
                | project = "docket"
                , why = "a why"
                , session = "s1"
              }
            ]
    }


requested : Page.Msg -> Page.Model -> List ( String, String )
requested msg m =
    Main.requestsFor m msg |> List.map (\r -> ( r.method, r.url ))


keydown : String -> Encode.Value
keydown key =
    Encode.object
        [ ( "key", Encode.string key )
        , ( "ctrlKey", Encode.bool False )
        , ( "altKey", Encode.bool False )
        , ( "metaKey", Encode.bool False )
        , ( "shiftKey", Encode.bool False )
        , ( "repeat", Encode.bool False )
        , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
        ]


without : List String -> Encode.Value -> Encode.Value
without names value =
    Decode.decodeValue (Decode.keyValuePairs Decode.value) value
        |> Result.withDefault []
        |> List.filter (\( name, _ ) -> not (List.member name names))
        |> Encode.object


belowMark : Selector
belowMark =
    attribute (Html.Attributes.attribute "data-below" "")
