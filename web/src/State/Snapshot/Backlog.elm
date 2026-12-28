module State.Snapshot.Backlog exposing (Backlog, Found, Group, Item, Node(..), Project, Ref, ReportBead, countText, decoder, encode, find, groups, inOrder, isEpic, matchText)

{-| The beads that are not closed, by project, as docket sends them to the
page.
-}

import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Set exposing (Set)


{-| The unclosed beads of the projects docket knows, as the server lists them.
seq is the log seq the reply holds every change up to; 0 when it named none.
workspace is the folder sessions can be started in, "" when docket has none.
-}
type alias Backlog =
    { seq : Int
    , workspace : String
    , projects : List Project
    , reportBeads : List ReportBead
    }


{-| How far the bead of a listed report is. title and status are "" when error
says why they are not known, and all three while docket is still looking.
-}
type alias ReportBead =
    { id : String
    , title : String
    , status : String
    , error : String
    }


{-| Names a bead of the backlog; two projects can list the same id.
-}
type alias Ref =
    { project : String
    , id : String
    }


{-| A project of the backlog. error is why its beads could not be listed, and
readyError why the ready ones could not be told apart; each is the sentence the
server words, to be shown as it is. startAs is the name a start takes for the
project, Nothing when no session can be started in it.
-}
type alias Project =
    { project : String
    , name : String
    , startAs : Maybe String
    , beads : List Item
    , error : Maybe String
    , readyError : Maybe String
    }


{-| A bead as the backlog lists it.
-}
type alias Item =
    { id : String
    , title : String
    , status : String
    , priority : Int
    , kind : String
    , parent : Maybe String
    , labels : List String
    , ready : Bool
    }


{-| The beads shown together under one heading: an epic's, or those under no
epic. below holds those one level under the heading.
-}
type alias Group =
    { epic : Maybe Item
    , below : List Node
    }


{-| A listed bead or epic with those one level under it: the listed ones that
name it as their parent.
-}
type Node
    = Node Item (List Node)


{-| How many beads a project lists and how many of them are ready, epics
included. It says nothing of ready ones when there are none or bd could not tell
them.
-}
countText : Project -> String
countText project =
    if project.error /= Nothing then
        "beads not listed"

    else if List.isEmpty project.beads then
        "no beads"

    else
        let
            listed : Int
            listed =
                List.length project.beads

            ready : Int
            ready =
                List.length (List.filter .ready project.beads)

            total : String
            total =
                beadCount listed
        in
        if ready == 0 || project.readyError /= Nothing then
            total

        else
            total ++ ", " ++ String.fromInt ready ++ " ready"


{-| What a project's line counts during a search: how many of its beads match.
-}
matchText : Int -> Int -> String
matchText matches listed =
    String.fromInt matches ++ " of " ++ beadCount listed


beadCount : Int -> String
beadCount count =
    if count == 1 then
        "1 bead"

    else
        String.fromInt count ++ " beads"


{-| What a search leaves of a project's beads: those to list, in the order
given, the ids of those listed only because a match stands under them, and how
many match.
-}
type alias Found =
    { beads : List Item
    , above : Set String
    , matches : Int
    }


{-| The beads whose labels hold every word of the text, in either case, and
those above them. A text with no word matches every bead.
-}
find : String -> List Item -> Found
find text items =
    let
        words : List String
        words =
            List.filter (not << String.isEmpty) (String.words (String.toLower text))

        matching : List Item
        matching =
            List.filter (holdsEvery words) items

        listed : Dict String Item
        listed =
            byId items

        shown : Set String
        shown =
            List.foldl (withAncestors listed) Set.empty matching
    in
    { beads = List.filter (\item -> Set.member item.id shown) items
    , above = Set.diff shown (Set.fromList (List.map .id matching))
    , matches = List.length matching
    }


holdsEvery : List String -> Item -> Bool
holdsEvery words item =
    List.all (\word -> List.any (String.toLower >> String.contains word) item.labels) words


{-| Adds the bead and those above it to the ids found, up to one found already.
-}
withAncestors : Dict String Item -> Item -> Set String -> Set String
withAncestors listed item found =
    if Set.member item.id found then
        found

    else
        case listedParent listed item of
            Just parent ->
                withAncestors listed parent (Set.insert item.id found)

            Nothing ->
                Set.insert item.id found


byId : List Item -> Dict String Item
byId items =
    Dict.fromList (List.map (\item -> ( item.id, item )) items)


{-| A project's beads as trees: first the group of the beads under no epic, when
there are any, then a group for each epic without a parent, in the order given.
A bead whose parent is not listed counts as without one. In a ring of parents
the one given first stands at the top. Beads with the same parent, and those
under no epic, have the ready ones first, then the rest, each in the order given.
-}
groups : List Item -> List Group
groups items =
    let
        listed : Dict String Item
        listed =
            byId items

        tops : Set String
        tops =
            ringTops listed items

        parentOf : Item -> Maybe String
        parentOf item =
            if Set.member item.id tops then
                Nothing

            else
                Maybe.map .id (listedParent listed item)

        children : Dict String (List Item)
        children =
            List.foldr
                (\item found ->
                    case parentOf item of
                        Just parentId ->
                            Dict.update parentId (Maybe.withDefault [] >> (::) item >> Just) found

                        Nothing ->
                            found
                )
                Dict.empty
                items

        ( epics, loose ) =
            List.partition isEpic (List.filter (\item -> parentOf item == Nothing) items)

        epicGroups : List Group
        epicGroups =
            List.map (\epic -> { epic = Just epic, below = nodesBelow children epic }) epics
    in
    case readyFirst loose of
        [] ->
            epicGroups

        first ->
            { epic = Nothing, below = List.map (node children) first } :: epicGroups


node : Dict String (List Item) -> Item -> Node
node children item =
    Node item (nodesBelow children item)


nodesBelow : Dict String (List Item) -> Item -> List Node
nodesBelow children item =
    Dict.get item.id children
        |> Maybe.withDefault []
        |> readyFirst
        |> List.map (node children)


{-| The beads in the order the groups show them, each ahead of those below it.
-}
inOrder : List Item -> List Item
inOrder items =
    groups items
        |> List.concatMap
            (\group -> List.filterMap identity [ group.epic ] ++ flatten group.below [])


{-| The beads of the pending nodes, each ahead of those below it. found holds
those already taken, the latest first.
-}
flatten : List Node -> List Item -> List Item
flatten pending found =
    case pending of
        [] ->
            List.reverse found

        (Node item below) :: rest ->
            flatten (below ++ rest) (item :: found)


listedParent : Dict String Item -> Item -> Maybe Item
listedParent listed item =
    Maybe.andThen (\parentId -> Dict.get parentId listed) item.parent


{-| The ids of the beads that stand at the top of a ring of parents: in each
ring, the one given first.
-}
ringTops : Dict String Item -> List Item -> Set String
ringTops listed items =
    let
        positions : Dict String Int
        positions =
            Dict.fromList (List.indexedMap (\position item -> ( item.id, position )) items)

        firstGiven : List String -> Maybe String
        firstGiven ids =
            List.head (List.sortBy (\beadId -> Maybe.withDefault 0 (Dict.get beadId positions)) ids)

        visit : Item -> { passed : Set String, tops : Set String } -> { passed : Set String, tops : Set String }
        visit item seen =
            if Set.member item.id seen.passed then
                seen

            else
                let
                    ( climbed, ring ) =
                        climb listed seen.passed Set.empty [] item
                in
                { passed = Set.union climbed seen.passed
                , tops =
                    case firstGiven ring of
                        Just top ->
                            Set.insert top seen.tops

                        Nothing ->
                            seen.tops
                }
    in
    (List.foldl visit { passed = Set.empty, tops = Set.empty } items).tops


{-| Follows parents up from a bead until there is none, or one passed by an
earlier climb or by this one. Gives the ids this climb passed, and those of the
ring it closed, none when it closed none. path holds the ids of climbed, the
latest first.
-}
climb : Dict String Item -> Set String -> Set String -> List String -> Item -> ( Set String, List String )
climb listed passed climbed path item =
    let
        nowClimbed : Set String
        nowClimbed =
            Set.insert item.id climbed
    in
    case listedParent listed item of
        Nothing ->
            ( nowClimbed, [] )

        Just parent ->
            if Set.member parent.id nowClimbed then
                ( nowClimbed, parent.id :: idsAfter parent.id (item.id :: path) [] )

            else if Set.member parent.id passed then
                ( nowClimbed, [] )

            else
                climb listed passed nowClimbed (item.id :: path) parent


{-| The ids of a path climbed since the given one, added to those found. The
path holds the latest first.
-}
idsAfter : String -> List String -> List String -> List String
idsAfter beadId path found =
    case path of
        [] ->
            found

        latest :: earlier ->
            if latest == beadId then
                found

            else
                idsAfter beadId earlier (latest :: found)


{-| The ready beads, then the rest, each in the order given.
-}
readyFirst : List Item -> List Item
readyFirst items =
    let
        ( ready, rest ) =
            List.partition .ready items
    in
    ready ++ rest


{-| Whether a bead is an epic, which is listed as a heading.
-}
isEpic : Item -> Bool
isEpic item =
    item.kind == "epic"


{-| Reads the whole reply of GET /api/backlog.
-}
decoder : Decoder Backlog
decoder =
    Decode.map4 Backlog
        (Decode.oneOf [ Decode.field "seq" Decode.int, Decode.succeed 0 ])
        (Decode.oneOf [ Decode.field "workspace" Decode.string, Decode.succeed "" ])
        (Decode.field "projects" (Decode.list projectDecoder))
        (Decode.oneOf
            [ Decode.field "reportBeads" (Decode.list reportBeadDecoder)
            , Decode.succeed [] -- a backlog saved before reports were listed
            ]
        )


reportBeadDecoder : Decoder ReportBead
reportBeadDecoder =
    let
        optional : String -> Decoder String
        optional name =
            Decode.oneOf [ Decode.field name Decode.string, Decode.succeed "" ]
    in
    Decode.map4 ReportBead
        (Decode.field "id" Decode.string)
        (optional "title")
        (optional "status")
        (optional "error")


encodeReportBead : ReportBead -> Encode.Value
encodeReportBead bead =
    Encode.object
        [ ( "id", Encode.string bead.id )
        , ( "title", Encode.string bead.title )
        , ( "status", Encode.string bead.status )
        , ( "error", Encode.string bead.error )
        ]


projectDecoder : Decoder Project
projectDecoder =
    Decode.map6 Project
        (Decode.field "project" Decode.string)
        (Decode.field "name" Decode.string)
        (Decode.maybe (Decode.field "startAs" Decode.string))
        (Decode.field "beads" (Decode.list itemDecoder))
        (Decode.maybe (Decode.field "error" Decode.string))
        (Decode.maybe (Decode.field "readyError" Decode.string))


itemDecoder : Decoder Item
itemDecoder =
    Decode.map8 Item
        (Decode.field "id" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "status" Decode.string)
        (Decode.field "priority" Decode.int)
        (Decode.field "type" Decode.string)
        (Decode.maybe (Decode.field "parent" Decode.string))
        (Decode.field "labels" (Decode.list Decode.string))
        (Decode.field "ready" Decode.bool)


{-| The inverse of decoder.
-}
encode : Backlog -> Encode.Value
encode backlog =
    Encode.object
        [ ( "seq", Encode.int backlog.seq )
        , ( "workspace", Encode.string backlog.workspace )
        , ( "projects", Encode.list encodeProject backlog.projects )
        , ( "reportBeads", Encode.list encodeReportBead backlog.reportBeads )
        ]


encodeProject : Project -> Encode.Value
encodeProject project =
    Encode.object
        ([ ( "project", Encode.string project.project )
         , ( "name", Encode.string project.name )
         , ( "beads", Encode.list encodeItem project.beads )
         ]
            ++ optionalString "startAs" project.startAs
            ++ optionalString "error" project.error
            ++ optionalString "readyError" project.readyError
        )


encodeItem : Item -> Encode.Value
encodeItem item =
    Encode.object
        ([ ( "id", Encode.string item.id )
         , ( "title", Encode.string item.title )
         , ( "status", Encode.string item.status )
         , ( "priority", Encode.int item.priority )
         , ( "type", Encode.string item.kind )
         , ( "labels", Encode.list Encode.string item.labels )
         , ( "ready", Encode.bool item.ready )
         ]
            ++ optionalString "parent" item.parent
        )


{-| The field of an object that is left out when it has no value.
-}
optionalString : String -> Maybe String -> List ( String, Encode.Value )
optionalString name value =
    case value of
        Just string ->
            [ ( name, Encode.string string ) ]

        Nothing ->
            []
