module Page.SavedPageTest exposing (suite)

{-| What main saves, as main saved it, held as text: a later change to the code
must still read each text and write it with the same names and values.

Each text was written by main's own encoders, from a made-up page. A field that
is written and is not in a text fails nothing here.

-}

import Dict exposing (Dict)
import Expect
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Main
import Page.Page as Page
import Page.SyncLine as SyncLine
import Reports.Reporter as Reporter
import State.Changes.SavedChanges as SavedChanges
import State.Changes.UnsentChanges as UnsentChanges
import Test exposing (Test, describe, test)
import TestPage


suite : Test
suite =
    describe "a page main saved"
        [ test "the saved texts hold every saved name with a value that is not empty" <|
            \_ ->
                [ modelOf report
                , modelOf reportByReference
                , parsed pageWithImage
                , parsed pageWithUnreadFile
                , parsed storedChanges
                ]
                    |> List.foldr (Result.map2 (::)) (Ok [])
                    |> Result.map (\texts -> List.filter (isEmptyIn texts) savedNames)
                    |> Expect.equal (Ok [])
        , test "the saved queue holds a refusal of each kind, a held refusal and a landed change" <|
            \_ ->
                modelOf report
                    |> Result.map (\page -> List.filter (isEmptyIn [ page ]) queueEntries)
                    |> Expect.equal (Ok [])
        , describe "is read and written again with each of its fields unchanged"
            (List.map pageRow
                [ { name = "the page a report holds", stored = modelOf report, opened = reportedModel report }
                , { name = "a page with an image, a bead that did not load and an empty log's board", stored = parsed pageWithImage, opened = savedModel pageWithImage }
                , { name = "a page with a file that did not load", stored = parsed pageWithUnreadFile, opened = savedModel pageWithUnreadFile }
                , { name = "a page with a loading bead, a loading file and a removal asked under the idle mark", stored = parsed pageWithLoadingPanels, opened = savedModel pageWithLoadingPanels }
                , { name = "a page with a removal asked under a landing", stored = parsed pageWithQuestionUnderLanding, opened = savedModel pageWithQuestionUnderLanding }
                ]
            )
        , test "is filed again with each field unchanged in the form that names its cards by reference" <|
            \_ ->
                Result.map2 lostFields
                    (modelOf reportByReference)
                    (reportedModel report |> Result.andThen filedByReference)
                    |> Expect.equal (Ok [])
        , test "a report that holds it opens with the names of its steps in order" <|
            \_ ->
                Decode.decodeString Page.reportDecoder report
                    |> Result.map .messages
                    |> Result.mapError Decode.errorToString
                    |> Expect.equal (Ok [ "Tick", "BeadOpened", "TypedChanged", "ReportScrolled" ])
        , test "the stored changes are 13 pending changes under their stored ids" <|
            \_ ->
                let
                    queue : UnsentChanges.Queue
                    queue =
                        SavedChanges.fromStorage storedChanges
                in
                ( (SyncLine.progress queue).count
                , SavedChanges.writes UnsentChanges.empty queue
                    |> List.filterMap (Decode.decodeValue (Decode.at [ "add", "id" ] Decode.string) >> Result.toMaybe)
                )
                    |> Expect.equal
                        ( 13
                        , [ "page-7:1", "page-7:2", "page-7:3", "page-7:4", "page-7:5", "page-7:6", "page-7:7", "page-7:8", "page-7:9", "page-7:10", "page-7:11", "page-7:12", "page-7:13" ]
                        )
        , test "the stored changes are written to storage again with each field unchanged, the push keys included" <|
            \_ ->
                Result.map2 lostFields
                    (parsed storedChanges)
                    (SavedChanges.writes UnsentChanges.empty (SavedChanges.fromStorage storedChanges)
                        |> List.filterMap (Decode.decodeValue (Decode.field "add" Decode.value) >> Result.toMaybe)
                        |> Encode.list identity
                        |> written
                    )
                    |> Expect.equal (Ok [])
        ]


type alias PageRow =
    { name : String
    , stored : Result String Json
    , opened : Result String Page.Model
    }


pageRow : PageRow -> Test
pageRow row =
    test row.name <|
        \_ ->
            Result.map2 lostFields
                row.stored
                (row.opened |> Result.andThen (Page.encodeModel >> written))
                |> Expect.equal (Ok [])



-- Reading the texts


savedModel : String -> Result String Page.Model
savedModel text =
    Decode.decodeString Page.modelDecoder text
        |> Result.mapError Decode.errorToString


reportedModel : String -> Result String Page.Model
reportedModel text =
    Decode.decodeString Page.reportDecoder text
        |> Result.mapError Decode.errorToString
        |> Result.andThen (.model >> Result.fromMaybe "the report holds no model")


{-| The model, by reference, that filing a report of this page stores, its
snapshot being one docket served with the ETag of the saved text.
-}
filedByReference : Page.Model -> Result String Json
filedByReference page =
    let
        box : Maybe Reporter.Reporter
        box =
            (Main.update (Page.ReporterMsg Reporter.ReportOpened) page |> Tuple.first).reporter.reporter
                |> Maybe.map (\reporter -> { reporter | text = "filed" })

        held : Reporter.State
        held =
            page.reporter
    in
    TestPage.reportStoreFor { page | reporter = { held | reporter = box }, boardTag = Just "\"0000000aaaaaaaaa\"", boardRestored = False } (Page.ReporterMsg (Reporter.ReportScrolled { x = 0, y = 0 }))
        |> List.head
        |> Maybe.andThen (Decode.decodeValue (Decode.at [ "put", "refPage" ] Decode.string) >> Result.toMaybe)
        |> Result.fromMaybe "no report was stored"
        |> Result.andThen modelOf


{-| The model of a report's text, as its JSON stands.
-}
modelOf : String -> Result String Json
modelOf text =
    Decode.decodeString (Decode.field "model" json) text
        |> Result.mapError Decode.errorToString


parsed : String -> Result String Json
parsed text =
    Decode.decodeString json text
        |> Result.mapError Decode.errorToString


written : Encode.Value -> Result String Json
written =
    Encode.encode 0 >> parsed



-- Comparing JSON


{-| A JSON value, with each leaf as its encoded text.
-}
type Json
    = JObject (Dict String Json)
    | JArray (List Json)
    | JLeaf String


json : Decoder Json
json =
    -- IGNORE TCO
    Decode.oneOf
        [ Decode.keyValuePairs (Decode.lazy (\() -> json)) |> Decode.map (Dict.fromList >> JObject)
        , Decode.list (Decode.lazy (\() -> json)) |> Decode.map JArray
        , Decode.value |> Decode.map (Encode.encode 0 >> JLeaf)
        ]


{-| Where the second value lacks or changes something the first one holds. A
field that only the second one has is not looked at; a list has to have as many
items in both.
-}
lostFields : Json -> Json -> List String
lostFields =
    lostAt "model"


lostAt : String -> Json -> Json -> List String
lostAt path stored again =
    -- IGNORE TCO
    case ( stored, again ) of
        ( JObject before, JObject after ) ->
            Dict.toList before
                |> List.concatMap
                    (\( key, value ) ->
                        case Dict.get key after of
                            Just other ->
                                lostAt (path ++ "." ++ key) value other

                            Nothing ->
                                [ path ++ "." ++ key ++ " is not written" ]
                    )

        ( JArray before, JArray after ) ->
            if List.length before == List.length after then
                List.map2 Tuple.pair before after
                    |> List.indexedMap (\index ( value, other ) -> lostAt (path ++ "." ++ String.fromInt index) value other)
                    |> List.concat

            else
                [ path ++ " had " ++ String.fromInt (List.length before) ++ " entries and is written with " ++ String.fromInt (List.length after) ]

        ( JLeaf before, JLeaf after ) ->
            if before == after then
                []

            else
                [ path ++ " was " ++ before ++ " and is written as " ++ after ]

        _ ->
            [ path ++ " is written as another kind of value" ]


{-| Whether no text holds a value at the path that is not empty. In a path, \* is
any item of a list or a dictionary.
-}
isEmptyIn : List Json -> String -> Bool
isEmptyIn texts path =
    List.concatMap (valuesAt (String.split "." path)) texts
        |> List.all (\value -> List.member value [ JLeaf "null", JLeaf "false", JLeaf "0", JLeaf "\"\"", JArray [], JObject Dict.empty ])


valuesAt : List String -> Json -> List Json
valuesAt path value =
    -- IGNORE TCO
    case ( path, value ) of
        ( [], _ ) ->
            [ value ]

        ( "*" :: rest, JObject fields ) ->
            List.concatMap (valuesAt rest) (Dict.values fields)

        ( "*" :: rest, JArray entries ) ->
            List.concatMap (valuesAt rest) entries

        ( key :: rest, JObject fields ) ->
            Dict.get key fields
                |> Maybe.map (valuesAt rest)
                |> Maybe.withDefault []

        _ ->
            []



-- The saved names


under : String -> List String -> List String
under path keys =
    List.map (\key -> path ++ "." ++ key) keys


queueEntries : List String
queueEntries =
    under "sync" [ "refusals", "sendRefusals", "closeRefusals", "removeRefusals", "notifyRefusal", "switchRefusal", "dismissRefusals", "renameRefusals", "feedRefusals", "refusedMessages", "held", "landed" ]


{-| Every name the page's encoders can write, once for each encoder that writes
it, at one place where a text holds it. The changes' own names are in the stored
changes, which are a list, so their paths start at an item.
-}
savedNames : List String
savedNames =
    List.concat
        [ [ "page", "boardTag", "board", "typed", "open", "optionDetails", "focused", "typing", "bead", "file", "scrollPending", "keyList", "reportList", "pressed", "openUnits", "foldedBriefings", "openWaiting", "openMessages", "foldedProjects", "layout", "beadTitles", "beadHover", "sync", "priorities", "reports", "connection", "push", "shiftHeld", "shiftPressed", "screen", "boardArrived", "start", "removing", "removingAsked", "scrollAwaitsSend", "lost", "earlier", "messageBoxes", "places", "renameBox" ]
        , [ "foldedBacklogProjects", "backlogLabels", "focusedBead", "choosing", "backlog", "ticked" ]
        , under "open.*" [ "card", "title" ]
        , under "openUnits.*" [ "project", "unit" ]
        , under "foldedBriefings.*" [ "session", "set" ]
        , under "openMessages.*" [ "session", "part" ]
        , under "layout.*" [ "project", "stacks" ]
        , under "layout.*.stacks.*" [ "session", "groups" ]
        , under "layout.*.stacks.*.groups.*" [ "source", "set", "ids" ]
        , under "beadHover" [ "id", "anchor", "error", "anchor.left", "anchor.bottom" ]
        , under "pressed.*" [ "folded", "controls", "typed", "unsent", "sending", "refused" ]
        , under "bead" [ "id", "state", "bead", "error" ]
        , under "bead.bead" [ "id", "title", "status", "labels", "description", "design", "acceptance_criteria", "notes" ]
        , under "file" [ "session", "path", "line", "state", "text", "type", "data", "error" ]
        , under "lost" [ "card", "question", "typed", "sent", "escapable" ]
        , under "earlier.*" [ "card", "loading", "error" ]
        , under "messageBoxes.*" [ "key", "session", "name", "project", "text" ]
        , under "renameBox" [ "session", "project", "text" ]
        , under "places.*" [ "name", "projects" ]
        , under "push" [ "blocked", "subscription", "subscription.endpoint" ]
        , under "connection" [ "offset", "repliedAt", "failures" ]
        , boardNames
        , syncNames
        , changeNames
        , under "priorities" [ "made", "pending", "landed", "refusals", "wait", "failures", "paused" ]
        , under "priorities.pending.*" [ "id", "bead", "project", "priority" ]
        , under "priorities.landed.*" [ "seq", "change" ]
        , under "priorities.refusals.*" [ "project", "bead", "why" ]
        , under "reports" [ "made", "entries", "out", "wait", "failures", "paused" ]
        , under "reports.entries.*" [ "id", "text", "files", "refused" ]
        , startNames
        , backlogNames
        ]


boardNames : List String
boardNames =
    List.concat
        [ under "board" [ "seq", "home", "prefixes", "sessions", "units", "running", "reports", "undo", "notifications", "scheduler", "feed" ]
        , under "board.notifications" [ "key", "devices" ]
        , under "board.scheduler" [ "on", "runs" ]
        , under "board.scheduler.runs.*" [ "epic", "flag", "flag.kind", "flag.at" ]
        , under "board.reports.*" [ "id", "text", "files", "bead", "at" ]
        , under "board.running.*" [ "session", "formerly", "name", "project", "status", "waitingFor", "docket", "takesMessages" ]
        , under "board.units.*" [ "unit", "project", "title", "standing", "step", "waitingOn", "until", "why", "stopped", "branch", "land", "leftovers", "session", "sessionName", "progress" ]
        , under "board.units.*.progress" [ "stories", "storiesDone", "started", "timedTo", "worked", "waited", "storyTimes", "lastStep" ]
        , under "board.feed.*" [ "id", "at", "session", "name", "project", "projectName", "title", "titleDoc", "doc" ]
        , under "board.sessions.*" [ "session", "project", "cards", "waiting", "firstPrompt", "landing", "landNote", "closable", "removed", "ended", "replacedBy", "idleSince", "name", "lastPrompt", "lastMessageDoc", "scheduledFor", "messages" ]
        , under "board.sessions.*.waiting" [ "waitingFor", "message", "messageDoc" ]
        , under "board.sessions.*.messages.*" [ "batch", "text", "change" ]
        , under "board.sessions.*.cards.*" [ "id", "source", "briefing", "briefingDoc", "question", "options", "recommendation", "why", "whyDoc", "details", "status", "answer", "kind", "follows", "topic" ]
        , under "board.sessions.*.cards.*" [ "cardRef" ]
        , under "board.sessions.*.cards.*.follows" [ "card", "question", "answer" ]
        , under "board.sessions.*.cards.*.details.*" [ "title", "body", "bodyDoc", "option" ]
        , under "board.sessions.*.lastMessageDoc.*" [ "kind", "inlines", "level", "ordered", "start", "items", "blocks", "language", "tokens", "align", "head", "rows" ]
        , under "board.sessions.*.lastMessageDoc.*.items.*" [ "task", "blocks" ]
        , under "board.sessions.*.lastMessageDoc.*.tokens.*" [ "class", "text" ]
        , under "board.sessions.*.lastMessageDoc.*.inlines.*" [ "kind", "text", "inlines", "link", "target" ]
        ]


syncNames : List String
syncNames =
    List.concat
        [ under "sync" [ "made", "pending", "past", "wait", "failures", "paused", "stored" ]
        , queueEntries
        , under "sync.landed.*" [ "seq", "change" ]
        , under "sync.held.*" [ "change", "why" ]
        , under "sync.removeRefusals.*" [ "name", "project", "why", "seq", "onWork" ]
        , under "sync.refusedMessages.*" [ "change", "why", "batch", "after" ]
        , under "sync.renameRefusals.*" [ "session", "typed", "old", "project", "why" ]
        ]


changeNames : List String
changeNames =
    List.concat
        [ under "*" [ "id", "card", "action", "before", "shows" ]
        , under "*.before" [ "status", "answer" ]
        , under "*.shows" [ "status", "answer" ]
        , under "*.action" [ "type", "answer", "of", "session", "cards", "on", "device", "name", "project", "onWork", "text", "old", "entry" ]
        , under "*.action.device" [ "endpoint", "keys", "keys.p256dh", "keys.auth" ]
        ]


startNames : List String
startNames =
    List.concat
        [ under "start" [ "shown", "project", "mode", "model", "prompt", "projects", "unlisted", "made", "refused", "wait", "queued", "held", "onForm", "beads", "blank" ]
        , under "start.wait" [ "id", "seconds", "failures", "paused" ]
        , under "start.queued.*" [ "id", "start" ]
        , under "start.queued.*.start" [ "project", "mode", "model", "prompt", "beads" ]
        , under "start.held.*" [ "id", "start", "refused", "paused" ]
        , under "start.onForm" [ "id", "start", "refused", "paused" ]
        ]


backlogNames : List String
backlogNames =
    List.concat
        [ under "focusedBead" [ "project", "id" ]
        , under "choosing" [ "project", "id" ]
        , under "ticked.*" [ "project", "id" ]
        , under "backlog" [ "seq", "workspace", "projects", "reportBeads" ]
        , under "backlog.projects.*" [ "project", "name", "beads", "startAs", "error", "readyError" ]
        , under "backlog.projects.*.beads.*" [ "id", "title", "status", "priority", "type", "labels", "ready", "parent" ]
        , under "backlog.reportBeads.*" [ "id", "title", "status", "error" ]
        ]



-- The saved texts


{-| A filed report, with its page whole.
-}
report : String
report =
    """{"commit":"abc123","model":{"page":"page-1","board":{"seq":5,"home":"/home/owner","prefixes":["sh","bl"],"sessions":[{"session":"s1","project":"/work/shop","cards":[{"id":"c1","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"details":[{"title":"Today","body":"We use 4747.","bodyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"option":"8080"}],"status":"open","answer":"a draft","kind":"security","topic":"the cart","follows":{"card":"c0","question":"Which host?","answer":"localhost"}},{"id":"c2","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"the server story; the docs carry on"}]}],"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"It is free on every machine."}]}],"details":[],"status":"open","answer":"","kind":""},{"id":"c3","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"the server story; the docs carry on"}]}],"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"It is free on every machine."}]}],"details":[],"status":"later","answer":"","kind":""},{"id":"c4","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"the server story; the docs carry on"}]}],"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"It is free on every machine."}]}],"details":[],"status":"open","answer":"","kind":""},{"id":"c5","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"the server story; the docs carry on"}]}],"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"It is free on every machine."}]}],"details":[],"status":"open","answer":"","kind":""},{"id":"c6","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"the server story; the docs carry on"}]}],"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"It is free on every machine."}]}],"details":[],"status":"sent","answer":"","kind":""}],"waiting":{"waitingFor":"permission","message":"May I?","messageDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}]},"firstPrompt":"Fix the cart","landing":true,"landNote":"landing dk-1","closable":true,"removed":true,"ended":true,"replacedBy":"s3","idleSince":1798000000001,"name":"cart","lastPrompt":"go on","lastMessageDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"see "},{"kind":"code","text":"make"},{"kind":"emphasis","inlines":[{"kind":"text","text":"soon"}]},{"kind":"strong","inlines":[{"kind":"text","text":"now"}]},{"kind":"strike","inlines":[{"kind":"text","text":"never"}]},{"kind":"link","link":"web","target":"https://example.test/a","inlines":[{"kind":"text","text":"the page"}]},{"kind":"break"}]},{"kind":"heading","level":2,"inlines":[{"kind":"text","text":"Plan"}]},{"kind":"list","ordered":true,"start":3,"items":[{"task":true,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"}]}]}]},{"kind":"quote","blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"quoted"}]}]},{"kind":"code","language":"elm","tokens":[{"class":"k","text":"let"}]},{"kind":"table","align":["left"],"head":[[{"kind":"text","text":"Port"}]],"rows":[[[{"kind":"text","text":"8080"}]]]},{"kind":"rule"}],"scheduledFor":"sh-12","messages":[{"batch":"b7","text":"also the tests","change":"page-5:1"}]},{"session":"s2","project":"/work/blog","cards":[{"id":"d1","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"the server story; the docs carry on"}]}],"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"It is free on every machine."}]}],"details":[],"status":"open","answer":"","kind":""}]}],"units":[{"unit":"sh-9","project":"/work/shop","title":"Ship it","standing":"blocked","step":"review","waitingOn":"human","until":"tomorrow","why":"a question","stopped":true,"branch":"sh-9-ship","land":"asked","leftovers":["sh-10"],"session":"s1","sessionName":"cart","progress":{"stories":4,"storiesDone":2,"started":1798000000002,"timedTo":1798000000003,"worked":60,"waited":30,"storyTimes":[20,40],"lastStep":"review"}}],"running":[{"session":"s1","formerly":["s0"],"name":"cart","project":"/work/shop","status":"waiting","waitingFor":"permission","docket":"on","takesMessages":true},{"session":"s2","formerly":[],"name":"posts","project":"/work/blog","status":"idle","waitingFor":"","docket":"on"}],"reports":[{"id":"r-1","text":"the box jumps","files":["shot.png"],"bead":"sh-11","at":1798000000006}],"undo":"c1","notifications":{"key":"vapid-key","devices":["https://push.example.test/dev1"]},"scheduler":{"on":true,"runs":[{"epic":"sh-1","flag":{"kind":"idle after nudge","at":1798000000004}}]},"feed":[{"id":"e1","at":1798000000005,"session":"s1","name":"cart","project":"/work/shop","projectName":"shop","title":"Landed","titleDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"doc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"see "},{"kind":"code","text":"make"},{"kind":"emphasis","inlines":[{"kind":"text","text":"soon"}]},{"kind":"strong","inlines":[{"kind":"text","text":"now"}]},{"kind":"strike","inlines":[{"kind":"text","text":"never"}]},{"kind":"link","link":"web","target":"https://example.test/a","inlines":[{"kind":"text","text":"the page"}]},{"kind":"break"}]},{"kind":"heading","level":2,"inlines":[{"kind":"text","text":"Plan"}]},{"kind":"list","ordered":true,"start":3,"items":[{"task":true,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"}]}]}]},{"kind":"quote","blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"quoted"}]}]},{"kind":"code","language":"elm","tokens":[{"class":"k","text":"let"}]},{"kind":"table","align":["left"],"head":[[{"kind":"text","text":"Port"}]],"rows":[[[{"kind":"text","text":"8080"}]]]},{"kind":"rule"}]}]},"typed":{"c1":"maybe 80"},"open":[{"card":"c1","title":"Today"}],"optionDetails":{"c1":"8080"},"focused":"c1","typing":"c1","bead":{"id":"sh-12","state":"shown","bead":{"id":"sh-12","title":"Ship the cart","status":"open","labels":["area:web"],"description":"the cart","design":"one page","acceptance_criteria":"it ships","notes":"soon"}},"file":{"session":"s1","path":"web/src/Main.elm","line":12,"state":"shown","text":"module Main"},"scrollPending":true,"keyList":true,"reportList":true,"pressed":{"c1":{"folded":true,"controls":true,"typed":"maybe 80","unsent":true,"sending":true,"refused":"already answered"}},"openUnits":[{"project":"/work/shop","unit":"sh-9"}],"foldedBriefings":[{"session":"s1","set":"c1"}],"openWaiting":["s1"],"openMessages":[{"session":"s1","part":"lastPrompt"}],"foldedProjects":["blog"],"layout":[{"project":"/work/shop","stacks":[{"session":"s1","groups":[{"source":"story-1","set":"c1","ids":["c1","c2","c3","c4","c5"]}]}]},{"project":"/work/blog","stacks":[{"session":"s2","groups":[{"source":"story-1","set":"c1","ids":["d1"]}]}]}],"beadTitles":{"sh-12":"Ship the cart"},"beadHover":{"id":"sh-12","anchor":{"left":110.5,"bottom":236},"error":"sh-12 was not found"},"sync":{"made":15,"pending":[{"id":"page-1:13","card":"c5","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}},{"id":"page-1:14","card":"c5","action":{"type":"takeBack","of":"page-1:13"},"before":{"status":"answered","answer":"8080"},"shows":{"status":"open","answer":""}},{"id":"page-1:15","card":"","action":{"type":"message","session":"s1","name":"cart","project":"shop","text":"waits to be sent"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}}],"landed":[{"seq":9,"change":{"id":"page-1:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}}},{"seq":9,"change":{"id":"page-1:8","card":"","action":{"type":"message","session":"s1","name":"cart","project":"shop","text":"first message"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}}}],"past":[{"id":"page-1:13","card":"c5","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}},{"id":"page-1:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}}],"refusals":{"c3":"already answered"},"sendRefusals":{"s1":"nothing to send"},"wait":1,"failures":1,"paused":true,"held":[{"change":{"id":"page-0:1","card":"c2","action":{"type":"pick","answer":"9090"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"9090"}},"why":"the card is gone"}],"notifyRefusal":"no such device","switchRefusal":"no scheduler","closeRefusals":{"s1":"the tab is busy"},"removeRefusals":{"s9":{"name":"old shop","project":"shop","why":"the session runs","seq":5,"onWork":true}},"refusedMessages":[{"change":{"id":"page-1:9","card":"","action":{"type":"message","session":"s1","name":"cart","project":"shop","text":"second message"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},"why":"the session ended","batch":7,"after":["page-1:8"]}],"dismissRefusals":{"s2":"nothing to dismiss"},"renameRefusals":{"s1":{"session":"s1","typed":"basket","old":"cart","project":"shop","why":"the name is taken"}},"feedRefusals":{"e1":"unknown entry e1"}},"priorities":{"made":3,"pending":[{"id":"page-1:p3","bead":"sh-3","project":"/work/shop","priority":2}],"landed":[{"seq":8,"change":{"id":"page-1:p1","bead":"sh-1","project":"/work/shop","priority":2}}],"refusals":[{"project":"/work/shop","bead":"sh-2","why":"bd said no"}],"wait":1,"failures":1,"paused":true},"reports":{"made":2,"entries":[{"id":"page-1:r1","text":"the first","files":["shot.png"],"refused":"too large"},{"id":"page-1:r2","text":"the second","files":["shot.png"],"refused":null}],"out":"page-1:r2","wait":null,"failures":1,"paused":false},"connection":{"offset":120,"repliedAt":1798000000007,"failures":1},"push":{"blocked":true,"subscription":{"endpoint":"https://push.example.test/dev1"}},"shiftHeld":["c1"],"shiftPressed":["c2"],"screen":"backlog","foldedBacklogProjects":["/work/blog"],"backlogLabels":"web","focusedBead":{"project":"/work/shop","id":"sh-12"},"choosing":{"project":"/work/shop","id":"sh-12"},"backlog":{"seq":3,"workspace":"/work","projects":[{"project":"/work/shop","name":"shop","beads":[{"id":"sh-12","title":"Ship the cart","status":"open","priority":2,"type":"task","labels":["area:web"],"ready":true,"parent":"sh-1"}],"startAs":"shop","error":"bd is slow","readyError":"no ready list"}],"reportBeads":[{"id":"sh-11","title":"The box jumps","status":"open","error":"bd is slow"}]},"ticked":[{"project":"/work/shop","id":"sh-12"}],"start":{"shown":true,"project":"shop","mode":"plan","model":"opus","prompt":"Do the cart","projects":["shop","blog"],"made":4,"refused":"no such project","wait":{"id":"page-1:s1","seconds":2,"failures":1,"paused":true},"queued":[{"id":"page-1:s2","start":{"project":"shop","mode":"plan","model":"opus","prompt":"Do the cart","beads":["sh-12"]}}],"held":[{"id":"page-1:s3","start":{"project":"shop","mode":"plan","model":"opus","prompt":"Do the cart","beads":["sh-12"]},"refused":"tmux is gone","paused":true}],"onForm":{"id":"page-1:s4","start":{"project":"shop","mode":"plan","model":"opus","prompt":"Do the cart","beads":["sh-12"]},"refused":"no window","paused":true},"beads":["sh-12"],"blank":true},"removing":"s2","removingAsked":"stack","scrollAwaitsSend":"s1","lost":{"card":"c7","question":"Which colour?","typed":"blue","sent":true,"escapable":true},"earlier":{"c1":{"card":{"id":"c1","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"details":[{"title":"Today","body":"We use 4747.","bodyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"option":"8080"}],"status":"open","answer":"a draft","kind":"security","follows":{"card":"c0","question":"Which host?","answer":"localhost"}}},"c2":{"loading":true},"c3":{"error":"no such card"},"c4":null},"messageBoxes":[{"key":"s1","session":"s1","name":"cart","project":"/work/shop","text":"half written"}],"renameBox":{"session":"s1","project":"shop","text":"basket"},"places":{"s1":{"name":"cart","projects":["shop"]}}},"restoreFrom":"model","messages":[{"type":"Tick"},{"type":"BeadOpened"},{"type":"TypedChanged"},{"type":"ReportScrolled"}],"scroll":{"x":3,"y":120},"connection":[{"page":"page-1","at":1798207140000,"how":"navigate","served":"worker","answered":null,"entries":[]}]}"""


{-| The same report's page as an upload sends it: its snapshot's cards named by
reference, with the snapshot's ETag.
-}
reportByReference : String
reportByReference =
    """{"commit":"abc123","model":{"page":"page-1","boardTag":"\\"0000000aaaaaaaaa\\"","board":{"seq":5,"home":"/home/owner","prefixes":["sh","bl"],"sessions":[{"session":"s1","project":"/work/shop","cards":[{"cardRef":"c1","status":"open","answer":"a draft","follows":{"answer":"localhost"}},{"cardRef":"c2","status":"open","answer":""},{"cardRef":"c3","status":"later","answer":""},{"cardRef":"c4","status":"open","answer":""},{"cardRef":"c5","status":"open","answer":""},{"cardRef":"c6","status":"sent"}],"waiting":{"waitingFor":"permission","message":"May I?","messageDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}]},"firstPrompt":"Fix the cart","landing":true,"landNote":"landing dk-1","closable":true,"removed":true,"ended":true,"replacedBy":"s3","idleSince":1798000000001,"name":"cart","lastPrompt":"go on","lastMessageDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"see "},{"kind":"code","text":"make"},{"kind":"emphasis","inlines":[{"kind":"text","text":"soon"}]},{"kind":"strong","inlines":[{"kind":"text","text":"now"}]},{"kind":"strike","inlines":[{"kind":"text","text":"never"}]},{"kind":"link","link":"web","target":"https://example.test/a","inlines":[{"kind":"text","text":"the page"}]},{"kind":"break"}]},{"kind":"heading","level":2,"inlines":[{"kind":"text","text":"Plan"}]},{"kind":"list","ordered":true,"start":3,"items":[{"task":true,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"}]}]}]},{"kind":"quote","blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"quoted"}]}]},{"kind":"code","language":"elm","tokens":[{"class":"k","text":"let"}]},{"kind":"table","align":["left"],"head":[[{"kind":"text","text":"Port"}]],"rows":[[[{"kind":"text","text":"8080"}]]]},{"kind":"rule"}],"scheduledFor":"sh-12","messages":[{"batch":"b7","text":"also the tests","change":"page-5:1"}]},{"session":"s2","project":"/work/blog","cards":[{"cardRef":"d1","status":"open","answer":""}]}],"units":[{"unit":"sh-9","project":"/work/shop","title":"Ship it","standing":"blocked","step":"review","waitingOn":"human","until":"tomorrow","why":"a question","stopped":true,"branch":"sh-9-ship","land":"asked","leftovers":["sh-10"],"session":"s1","sessionName":"cart","progress":{"stories":4,"storiesDone":2,"started":1798000000002,"timedTo":1798000000003,"worked":60,"waited":30,"storyTimes":[20,40],"lastStep":"review"}}],"running":[{"session":"s1","formerly":["s0"],"name":"cart","project":"/work/shop","status":"waiting","waitingFor":"permission","docket":"on","takesMessages":true},{"session":"s2","formerly":[],"name":"posts","project":"/work/blog","status":"idle","waitingFor":"","docket":"on"}],"reports":[{"id":"r-1","text":"the box jumps","files":["shot.png"],"bead":"sh-11","at":1798000000006}],"undo":"c1","notifications":{"key":"vapid-key","devices":["https://push.example.test/dev1"]},"scheduler":{"on":true,"runs":[{"epic":"sh-1","flag":{"kind":"idle after nudge","at":1798000000004}}]},"feed":[{"id":"e1","at":1798000000005,"session":"s1","name":"cart","project":"/work/shop","projectName":"shop","title":"Landed","titleDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"doc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"see "},{"kind":"code","text":"make"},{"kind":"emphasis","inlines":[{"kind":"text","text":"soon"}]},{"kind":"strong","inlines":[{"kind":"text","text":"now"}]},{"kind":"strike","inlines":[{"kind":"text","text":"never"}]},{"kind":"link","link":"web","target":"https://example.test/a","inlines":[{"kind":"text","text":"the page"}]},{"kind":"break"}]},{"kind":"heading","level":2,"inlines":[{"kind":"text","text":"Plan"}]},{"kind":"list","ordered":true,"start":3,"items":[{"task":true,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"}]}]}]},{"kind":"quote","blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"quoted"}]}]},{"kind":"code","language":"elm","tokens":[{"class":"k","text":"let"}]},{"kind":"table","align":["left"],"head":[[{"kind":"text","text":"Port"}]],"rows":[[[{"kind":"text","text":"8080"}]]]},{"kind":"rule"}]}]},"typed":{"c1":"maybe 80"},"open":[{"card":"c1","title":"Today"}],"optionDetails":{"c1":"8080"},"focused":"c1","typing":"c1","bead":{"id":"sh-12","state":"shown","bead":{"id":"sh-12","title":"Ship the cart","status":"open","labels":["area:web"],"description":"the cart","design":"one page","acceptance_criteria":"it ships","notes":"soon"}},"file":{"session":"s1","path":"web/src/Main.elm","line":12,"state":"shown","text":"module Main"},"scrollPending":true,"keyList":true,"reportList":true,"pressed":{"c1":{"folded":true,"controls":true,"typed":"maybe 80","unsent":true,"sending":true,"refused":"already answered"}},"openUnits":[{"project":"/work/shop","unit":"sh-9"}],"foldedBriefings":[{"session":"s1","set":"c1"}],"openWaiting":["s1"],"openMessages":[{"session":"s1","part":"lastPrompt"}],"foldedProjects":["blog"],"layout":[{"project":"/work/shop","stacks":[{"session":"s1","groups":[{"source":"story-1","set":"c1","ids":["c1","c2","c3","c4","c5"]}]}]},{"project":"/work/blog","stacks":[{"session":"s2","groups":[{"source":"story-1","set":"c1","ids":["d1"]}]}]}],"beadTitles":{"sh-12":"Ship the cart"},"beadHover":{"id":"sh-12","anchor":{"left":110.5,"bottom":236},"error":"sh-12 was not found"},"sync":{"made":15,"pending":[{"id":"page-1:13","card":"c5","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}},{"id":"page-1:14","card":"c5","action":{"type":"takeBack","of":"page-1:13"},"before":{"status":"answered","answer":"8080"},"shows":{"status":"open","answer":""}},{"id":"page-1:15","card":"","action":{"type":"message","session":"s1","name":"cart","project":"shop","text":"waits to be sent"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}}],"landed":[{"seq":9,"change":{"id":"page-1:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}}},{"seq":9,"change":{"id":"page-1:8","card":"","action":{"type":"message","session":"s1","name":"cart","project":"shop","text":"first message"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}}}],"past":[{"id":"page-1:13","card":"c5","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}},{"id":"page-1:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}}],"refusals":{"c3":"already answered"},"sendRefusals":{"s1":"nothing to send"},"wait":1,"failures":1,"paused":true,"held":[{"change":{"id":"page-0:1","card":"c2","action":{"type":"pick","answer":"9090"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"9090"}},"why":"the card is gone"}],"notifyRefusal":"no such device","switchRefusal":"no scheduler","closeRefusals":{"s1":"the tab is busy"},"removeRefusals":{"s9":{"name":"old shop","project":"shop","why":"the session runs","seq":5,"onWork":true}},"refusedMessages":[{"change":{"id":"page-1:9","card":"","action":{"type":"message","session":"s1","name":"cart","project":"shop","text":"second message"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},"why":"the session ended","batch":7,"after":["page-1:8"]}],"dismissRefusals":{"s2":"nothing to dismiss"},"renameRefusals":{"s1":{"session":"s1","typed":"basket","old":"cart","project":"shop","why":"the name is taken"}},"feedRefusals":{"e1":"unknown entry e1"}},"priorities":{"made":3,"pending":[{"id":"page-1:p3","bead":"sh-3","project":"/work/shop","priority":2}],"landed":[{"seq":8,"change":{"id":"page-1:p1","bead":"sh-1","project":"/work/shop","priority":2}}],"refusals":[{"project":"/work/shop","bead":"sh-2","why":"bd said no"}],"wait":1,"failures":1,"paused":true},"reports":{"made":2,"entries":[{"id":"page-1:r1","text":"the first","files":["shot.png"],"refused":"too large"},{"id":"page-1:r2","text":"the second","files":["shot.png"],"refused":null}],"out":"page-1:r2","wait":null,"failures":1,"paused":false},"connection":{"offset":120,"repliedAt":1798000000007,"failures":1},"push":{"blocked":true,"subscription":{"endpoint":"https://push.example.test/dev1"}},"shiftHeld":["c1"],"shiftPressed":["c2"],"screen":"backlog","foldedBacklogProjects":["/work/blog"],"backlogLabels":"web","focusedBead":{"project":"/work/shop","id":"sh-12"},"choosing":{"project":"/work/shop","id":"sh-12"},"backlog":{"seq":3,"workspace":"/work","projects":[{"project":"/work/shop","name":"shop","beads":[{"id":"sh-12","title":"Ship the cart","status":"open","priority":2,"type":"task","labels":["area:web"],"ready":true,"parent":"sh-1"}],"startAs":"shop","error":"bd is slow","readyError":"no ready list"}],"reportBeads":[{"id":"sh-11","title":"The box jumps","status":"open","error":"bd is slow"}]},"ticked":[{"project":"/work/shop","id":"sh-12"}],"start":{"shown":true,"project":"shop","mode":"plan","model":"opus","prompt":"Do the cart","projects":["shop","blog"],"made":4,"refused":"no such project","wait":{"id":"page-1:s1","seconds":2,"failures":1,"paused":true},"queued":[{"id":"page-1:s2","start":{"project":"shop","mode":"plan","model":"opus","prompt":"Do the cart","beads":["sh-12"]}}],"held":[{"id":"page-1:s3","start":{"project":"shop","mode":"plan","model":"opus","prompt":"Do the cart","beads":["sh-12"]},"refused":"tmux is gone","paused":true}],"onForm":{"id":"page-1:s4","start":{"project":"shop","mode":"plan","model":"opus","prompt":"Do the cart","beads":["sh-12"]},"refused":"no window","paused":true},"beads":["sh-12"],"blank":true},"removing":"s2","removingAsked":"stack","scrollAwaitsSend":"s1","lost":{"card":"c7","question":"Which colour?","typed":"blue","sent":true,"escapable":true},"earlier":{"c1":{"card":{"id":"c1","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"details":[{"title":"Today","body":"We use 4747.","bodyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"short"}]}],"option":"8080"}],"status":"open","answer":"a draft","kind":"security","follows":{"card":"c0","question":"Which host?","answer":"localhost"}}},"c2":{"loading":true},"c3":{"error":"no such card"},"c4":null},"messageBoxes":[{"key":"s1","session":"s1","name":"cart","project":"/work/shop","text":"half written"}],"renameBox":{"session":"s1","project":"shop","text":"basket"},"places":{"s1":{"name":"cart","projects":["shop"]}}},"restoreFrom":"model","messages":[{"type":"Tick"},{"type":"BeadOpened"},{"type":"TypedChanged"},{"type":"ReportScrolled"}],"scroll":{"x":3,"y":120},"connection":[{"page":"page-1","at":1798207140000,"how":"navigate","served":"worker","answered":null,"entries":[]}]}"""


pageWithImage : String
pageWithImage =
    """{"page":"page-1","board":{"seq":0,"home":"","prefixes":[],"sessions":[],"units":[],"running":[],"reports":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":{"id":"sh-99","state":"error","error":"sh-99 was not found"},"file":{"session":"s1","path":"shot.png","line":null,"state":"image","type":"image/png","data":"aGVsbG8="},"scrollPending":false,"keyList":false,"reportList":false,"sync":{"made":0,"pending":[{"id":"page-0:2","card":"c3","action":{"type":"pick","answer":"9090"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"9090"}}],"landed":[],"past":[{"id":"page-0:2","card":"c3","action":{"type":"pick","answer":"9090"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"9090"}}],"refusals":{},"sendRefusals":{},"wait":0,"failures":0,"paused":false,"stored":["page-0:2"],"held":[{"change":{"id":"page-0:1","card":"c2","action":{"type":"pick","answer":"9090"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"9090"}},"why":"the card is gone"}]},"reports":{"made":0,"entries":[{"id":"page-1:r1","text":"a third","files":["shot.png"],"refused":null}],"out":null,"wait":1,"failures":1,"paused":true},"boardArrived":true,"start":{"shown":true,"project":"","mode":"","prompt":"","unlisted":"tmux does not answer","made":0}}"""


pageWithUnreadFile : String
pageWithUnreadFile =
    """{"page":"page-1","board":{"seq":0,"home":"","prefixes":[],"sessions":[],"units":[],"running":[],"reports":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":null,"file":{"session":"s1","path":"gone.txt","line":null,"state":"error","error":"no such file"},"scrollPending":false,"keyList":false,"reportList":false}"""


pageWithLoadingPanels : String
pageWithLoadingPanels =
    """{"page":"page-1","board":{"seq":0,"home":"","prefixes":[],"sessions":[],"units":[],"running":[],"reports":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":{"id":"sh-98","state":"loading"},"file":{"session":"s1","path":"slow.txt","line":null,"state":"loading"},"scrollPending":false,"keyList":false,"reportList":false,"removing":"s1","removingAsked":"idle"}"""


pageWithQuestionUnderLanding : String
pageWithQuestionUnderLanding =
    """{"page":"page-1","board":{"seq":0,"home":"","prefixes":[],"sessions":[],"units":[],"running":[],"reports":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":null,"file":null,"scrollPending":false,"keyList":false,"reportList":false,"removing":"s2","removingAsked":"landing"}"""


{-| The pending changes in the page's storage, one of each kind.
-}
storedChanges : String
storedChanges =
    """[{"id":"page-7:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}},{"id":"page-7:2","card":"c1","action":{"type":"takeBack","of":"page-7:1"},"before":{"status":"answered","answer":"8080"},"shows":{"status":"open","answer":""}},{"id":"page-7:3","card":"c2","action":{"type":"typed","answer":"maybe 80"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"maybe 80"}},{"id":"page-7:4","card":"c3","action":{"type":"park"},"before":{"status":"open","answer":""},"shows":{"status":"later","answer":""}},{"id":"page-7:5","card":"","action":{"type":"send","session":"s1","cards":["c2"]},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},{"id":"page-7:6","card":"","action":{"type":"notify","on":true,"device":{"endpoint":"https://push.example.test/dev1","keys":{"p256dh":"generated-p256dh","auth":"generated-auth"}}},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},{"id":"page-7:7","card":"","action":{"type":"switchScheduler","on":true},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},{"id":"page-7:8","card":"","action":{"type":"close","session":"s1"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},{"id":"page-7:9","card":"","action":{"type":"remove","session":"s2","name":"posts","project":"blog","cards":["d1"],"onWork":true},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},{"id":"page-7:10","card":"","action":{"type":"message","session":"s1","name":"cart","project":"shop","text":"also the docs"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},{"id":"page-7:11","card":"","action":{"type":"dismiss","session":"s2"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},{"id":"page-7:12","card":"","action":{"type":"rename","session":"s1","name":"basket","old":"cart","project":"shop"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},{"id":"page-7:13","card":"","action":{"type":"readEntry","entry":"e1"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}}]"""
