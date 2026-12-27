module StartFixtures exposing (Post, asStored, backlogOf, bead, body, bothProjects, box, boxIs, buttonMarked, buttonReads, buttonUnmarked, choices, editableHolding, editableWith, emptied, failed, filled, flagsHolding, form, frozen, frozenHolding, has, landed, listed, listedProject, movedOn, named, postOf, posted, projectOf, prompt, promptWithBoth, refusal, refused, reload, reloaded, reportOf, restoredFrom, secondRefusal, secondRefused, section, selectable, selected, selectionHolding, start, startPost, starts, storageAfter, storageAtLoad, storedStart, tick, tickAlpha, ticked, ticksToStart, unreachable, valued, writesOf)

{-| What two or more of the start's test files set up and check.
-}

import Backlog
import BacklogTab
import Dict exposing (Dict)
import Expect exposing (Expectation)
import Fixtures exposing (emptyBacklog, emptyItem, emptyProject)
import Flags
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page
import StartForm
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, checked, containing, disabled, exactText, id, tag, text)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)



-- SELECTIONS


{-| The backlog page over the board, listing alpha and beta.
-}
selectable : Page.Model
selectable =
    apply [ Main.TabOpened "backlog", bothProjects ] start


{-| al-2 and then al-1 ticked.
-}
ticked : Page.Model
ticked =
    apply [ tickAlpha "al-2", tickAlpha "al-1" ] selectable


{-| The form opened from the two ticks and filled in.
-}
selected : Page.Model
selected =
    apply [ Main.BacklogTabMsg BacklogTab.SelectionStartPressed, Main.StartFormMsg (StartForm.StartModePicked "auto"), Main.StartFormMsg (StartForm.StartPromptTyped prompt) ] ticked


bothProjects : Main.Msg
bothProjects =
    backlogOf [ listedProject "alpha" [ "al-1", "al-2", "al-3" ], listedProject "beta" [ "be-1" ] ]


backlogOf : List Backlog.Project -> Main.Msg
backlogOf projects =
    Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Ok { emptyBacklog | workspace = "/w", projects = projects }))


{-| A project of /w a session can be started in.
-}
projectOf : String -> List Backlog.Item -> Backlog.Project
projectOf name beads =
    { emptyProject | project = "/w/" ++ name, name = name, startAs = Just name, beads = beads }


listedProject : String -> List String -> Backlog.Project
listedProject name ids =
    projectOf name (List.map bead ids)


bead : String -> Backlog.Item
bead beadId =
    { emptyItem | id = beadId, ready = False }


tick : String -> String -> Main.Msg
tick project beadId =
    Main.BacklogTabMsg (BacklogTab.BeadTicked { project = "/w/" ++ project, id = beadId })


tickAlpha : String -> Main.Msg
tickAlpha =
    tick "alpha"


promptWithBoth : String
promptWithBoth =
    "/workflow:majordomo fix the flaky test\n\nBeads: al-1, al-2"


postOf : String -> String -> String -> String -> Post
postOf page change project firstPrompt =
    { method = "POST"
    , url = "/api/sessions/start"
    , headers = [ ( "Docket-Change", change ), ( "Docket-Page", page ) ]
    , body = Just (Ok (Dict.fromList [ ( "project", project ), ( "mode", "auto" ), ( "prompt", firstPrompt ) ]))
    }


{-| A submit posts this, as the page's next start.
-}
posted : String -> String -> String -> Page.Model -> Expectation
posted page project firstPrompt model =
    starts model (Main.StartFormMsg StartForm.StartSubmitted)
        |> List.map (\post -> ( List.map Tuple.second (List.filter (Tuple.first >> (==) "Docket-Page") post.headers), post.body ))
        |> Expect.equal [ ( [ page ], (postOf page "" project firstPrompt).body ) ]


section : String -> Query.Single msg -> Query.Single msg
section name =
    Query.find [ dataPiece "backlog-project", containing [ dataPart "name", containing [ exactText name ] ] ]


box : String -> String -> Page.Model -> Query.Single Main.Msg
box project beadId =
    viewing
        >> section project
        >> Query.find
            [ tag "input"
            , attribute (Html.Attributes.type_ "checkbox")
            , attribute (Html.Attributes.attribute "aria-label" ("Select " ++ beadId))
            ]


boxIs : Bool -> Bool -> Query.Single msg -> Expectation
boxIs isTicked isDisabled =
    Expect.all
        [ Query.has [ tag "input" ]
        , has isTicked (checked True)
        , has isDisabled (disabled True)
        ]


has : Bool -> Selector -> Query.Single msg -> Expectation
has wanted selector =
    if wanted then
        Query.has [ selector ]

    else
        Query.hasNot [ selector ]


buttonReads : String -> Bool -> Page.Model -> Expectation
buttonReads label isDisabled =
    viewing
        >> Query.find [ id "start-selected" ]
        >> Expect.all
            [ Query.has [ exactText label ]
            , has isDisabled (disabled True)
            ]


{-| The form naming this project, with no picker, holding this text.
-}
selectionHolding : String -> String -> Page.Model -> Expectation
selectionHolding project firstPrompt =
    form
        >> Expect.all
            [ choices "start-project" >> Query.count (Expect.equal 0)
            , Query.find [ dataPart "project" ] >> Query.has [ exactText project ]
            , Query.find [ id "start-prompt" ] >> Query.has [ valued firstPrompt ]
            ]



-- PAGES AND MESSAGES


{-| A page showing one stack with one open card.
-}
start : Page.Model
start =
    apply [ TestPage.boardLoaded Fixtures.board ] TestPage.fresh


{-| The form open and filled in.
-}
filled : Page.Model
filled =
    apply
        [ Main.StartFormMsg StartForm.StartOpened
        , listed
        , Main.StartFormMsg (StartForm.StartProjectPicked "docket")
        , Main.StartFormMsg (StartForm.StartModePicked "auto")
        , Main.StartFormMsg (StartForm.StartPromptTyped prompt)
        ]
        start


{-| What storage holds after the filled form was submitted.
-}
storedStart : Maybe String
storedStart =
    Main.unsentWritesFor filled (Main.StartFormMsg StartForm.StartSubmitted)
        |> List.foldl TestPage.storageWrite []
        |> Encode.list identity
        |> Encode.encode 0
        |> Just


{-| The page reloaded while its start was not confirmed.
-}
reloaded : Page.Model
reloaded =
    Main.init { flags | page = "page-2", unsent = storedStart }
        |> Tuple.first


{-| The page loaded with this in storage.
-}
reload : String -> List Encode.Value -> Page.Model
reload page held =
    Main.init (flagsHolding page held)
        |> Tuple.first


{-| What the board's page is started with when storage holds this.
-}
flagsHolding : String -> List Encode.Value -> Flags.Flags
flagsHolding page held =
    { flags | page = page, unsent = Just (asStored held) }


asStored : List Encode.Value -> String
asStored held =
    Encode.encode 0 (Encode.list identity held)


{-| What storage holds once the page has loaded with this in it.
-}
storageAtLoad : String -> List Encode.Value -> List Encode.Value
storageAtLoad page held =
    List.foldl TestPage.storageWrite held (Page.unsentWritesAtStart (flagsHolding page held))


{-| What storage holds after the page takes these messages.
-}
storageAfter : List Main.Msg -> Page.Model -> List Encode.Value -> List Encode.Value
storageAfter msgs model stored =
    msgs
        |> List.foldl
            (\msg ( m, held ) ->
                ( apply [ msg ] m, List.foldl TestPage.storageWrite held (Main.unsentWritesFor m msg) )
            )
            ( model, stored )
        |> Tuple.second


restoredFrom : Page.Model -> Page.Model
restoredFrom live =
    Main.init { flags | page = "page-2", report = Just "r1" }
        |> Tuple.first
        |> apply [ Main.ReportLoaded (reportOf live) ]


{-| The report filed from this page, as read back.
-}
reportOf : Page.Model -> Result String Page.Report
reportOf model =
    TestPage.filedPage { x = 0, y = 0 } model
        |> Decode.decodeValue Page.reportDecoder
        |> Result.mapError Decode.errorToString


prompt : String
prompt =
    "/workflow:majordomo fix the flaky test"


unreachable : Main.Msg
unreachable =
    Main.StartFormMsg (StartForm.ProjectsLoaded (Err "Cannot reach the server"))


listed : Main.Msg
listed =
    Main.StartFormMsg (StartForm.ProjectsLoaded (Ok [ "docket", "shop" ]))


landed : Main.Msg
landed =
    TestPage.replyLanded "page-1:s1" 5


failed : Main.Msg
failed =
    TestPage.replyFailed "page-1:s1"


refusal : String
refusal =
    "rex could not open the tab: no such session"


refused : Main.Msg
refused =
    TestPage.replyRefused "page-1:s1" refusal


secondRefusal : String
secondRefusal =
    "rex could not create the session docket"


secondRefused : Main.Msg
secondRefused =
    TestPage.replyRefused "page-3:s1" secondRefusal


emptied : Main.Msg
emptied =
    Main.StartFormMsg (StartForm.StartPromptTyped "")


{-| The owner empties the first prompt, closes the form with Esc and opens it.
-}
movedOn : List Main.Msg
movedOn =
    [ emptied, Main.EscapePressed, Main.StartFormMsg StartForm.StartOpened, listed ]



-- REQUESTS AND STORAGE


type alias Post =
    { method : String
    , url : String
    , headers : List ( String, String )
    , body : Maybe (Result Decode.Error (Dict String String))
    }


body : String -> Result Decode.Error (Dict String String)
body firstPrompt =
    Ok (Dict.fromList [ ( "project", "docket" ), ( "mode", "auto" ), ( "prompt", firstPrompt ) ])


startPost : String -> String -> String -> Post
startPost page change firstPrompt =
    { method = "POST"
    , url = "/api/sessions/start"
    , headers = [ ( "Docket-Change", change ), ( "Docket-Page", page ) ]
    , body = Just (body firstPrompt)
    }


{-| The starts among the requests the message sets off.
-}
starts : Page.Model -> Main.Msg -> List Post
starts model msg =
    Main.requestsFor model msg
        |> List.filter (\r -> r.url == "/api/sessions/start")
        |> List.map
            (\r ->
                { method = r.method
                , url = r.url
                , headers = List.sort r.headers
                , body = Maybe.map (Decode.decodeValue (Decode.dict Decode.string)) r.body
                }
            )


{-| How many ticks it takes until one sends the start, and what it sends; gives
up after 20 with nothing.
-}
ticksToStart : Page.Model -> ( Int, List Post )
ticksToStart model =
    tickFrom 1 model


tickFrom : Int -> Page.Model -> ( Int, List Post )
tickFrom n model =
    let
        sent : List Post
        sent =
            starts model Main.RetryTicked
    in
    if List.isEmpty sent && n < 20 then
        tickFrom (n + 1) (apply [ Main.RetryTicked ] model)

    else
        ( n, sent )


{-| The writes to the page's storage that a message causes, as "add <id>" or
"remove <id>".
-}
writesOf : Main.Msg -> Page.Model -> List String
writesOf msg model =
    Main.unsentWritesFor model msg
        |> List.map named


named : Encode.Value -> String
named value =
    Decode.decodeValue
        (Decode.oneOf
            [ Decode.map (\change -> "add " ++ change) (Decode.at [ "add", "id" ] Decode.string)
            , Decode.map (\change -> "replace " ++ change) (Decode.at [ "replace", "id" ] Decode.string)
            , Decode.map (\change -> "remove " ++ change) (Decode.field "remove" Decode.string)
            ]
        )
        value
        |> Result.withDefault (Encode.encode 0 value)



-- THE VIEW


form : Page.Model -> Query.Single Main.Msg
form =
    viewing >> Query.find [ id "start-box" ]


choices : String -> Query.Single msg -> Query.Multiple msg
choices name =
    Query.findAll [ tag "input", attribute (Html.Attributes.type_ "radio"), attribute (Html.Attributes.name name) ]


valued : String -> Selector
valued value =
    attribute (Html.Attributes.value value)


buttonMarked : Query.Single msg -> Expectation
buttonMarked =
    Query.find [ id "start-button" ]
        >> Query.find [ dataPart "unsent" ]
        >> Query.has [ exactText "Not sent yet" ]


buttonUnmarked : Query.Single msg -> Expectation
buttonUnmarked =
    Query.find [ id "start-button" ]
        >> Expect.all [ Query.has [ id "start-button" ], Query.hasNot [ dataPart "unsent" ] ]


{-| The form holding the filled-in start, frozen, with no refusal.
-}
frozen : Page.Model -> Expectation
frozen =
    Expect.all
        [ frozenHolding "docket" "auto" prompt
        , form >> Query.hasNot [ dataPart "refused" ]
        ]


{-| The form offering the two listed projects and holding this start, nothing on
it to be changed or sent, marked as not sent yet.
-}
frozenHolding : String -> String -> String -> Page.Model -> Expectation
frozenHolding project mode firstPrompt =
    form
        >> Expect.all
            [ choices "start-project"
                >> Expect.all
                    [ Query.count (Expect.equal 2)
                    , Query.each (Query.has [ disabled True ])
                    ]
            , choices "start-mode"
                >> Expect.all
                    [ Query.count (Expect.equal 2)
                    , Query.each (Query.has [ disabled True ])
                    ]
            , Query.find [ valued project ] >> Query.has [ checked True ]
            , Query.find [ valued mode ] >> Query.has [ checked True ]
            , Query.find [ id "start-prompt" ] >> Query.has [ valued firstPrompt, disabled True ]
            , Query.find [ id "start-submit" ] >> Query.has [ disabled True ]
            , Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
            ]


{-| The form holding the filled-in start and this refusal, open to changes.
-}
editableWith : String -> Page.Model -> Expectation
editableWith why =
    editableHolding "docket" "auto" prompt why


{-| The form holding this start under this refusal, open to changes.
-}
editableHolding : String -> String -> String -> String -> Page.Model -> Expectation
editableHolding project mode firstPrompt why =
    form
        >> Expect.all
            [ Query.find [ dataPart "refused" ] >> Query.has [ text why ]
            , choices "start-project"
                >> Expect.all
                    [ Query.count (Expect.equal 2)
                    , Query.each (Query.hasNot [ disabled True ])
                    ]
            , choices "start-mode"
                >> Expect.all
                    [ Query.count (Expect.equal 2)
                    , Query.each (Query.hasNot [ disabled True ])
                    ]
            , Query.find [ valued project ] >> Query.has [ checked True ]
            , Query.find [ valued mode ] >> Query.has [ checked True ]
            , Query.find [ id "start-prompt" ] >> Expect.all [ Query.has [ valued firstPrompt ], Query.hasNot [ disabled True ] ]
            , Query.find [ id "start-submit" ] >> Expect.all [ Query.has [ id "start-submit" ], Query.hasNot [ disabled True ] ]
            , Query.hasNot [ dataPart "unsent" ]
            ]
