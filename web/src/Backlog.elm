module Backlog exposing (Backlog, Group, Item, Project, Ref, decoder, encode, groups, inOrder)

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
epic.
-}
type alias Group =
    { epic : Maybe Item
    , beads : List Item
    }


{-| A project's beads as groups: first the beads under no epic, when there are
any, then a group for each epic. A bead belongs to its nearest listed ancestor
that is an epic; an epic only heads its own group. Epics keep the order given.
In each group the ready beads come first, then the rest, each in the order given.
-}
groups : List Item -> List Group
groups items =
    let
        listed : Dict String Item
        listed =
            Dict.fromList (List.map (\item -> ( item.id, item )) items)

        ( epics, others ) =
            List.partition isEpic items

        placed : List ( Maybe String, Item )
        placed =
            List.map (\item -> ( epicAbove listed (Set.singleton item.id) item, item )) others

        under : Maybe String -> List Item
        under epicId =
            placed
                |> List.filter (\( above, _ ) -> above == epicId)
                |> List.map Tuple.second
                |> readyFirst

        epicGroups : List Group
        epicGroups =
            List.map (\epic -> { epic = Just epic, beads = under (Just epic.id) }) epics
    in
    case under Nothing of
        [] ->
            epicGroups

        loose ->
            { epic = Nothing, beads = loose } :: epicGroups


{-| The beads in the order the groups show them, each epic ahead of its beads.
-}
inOrder : List Item -> List Item
inOrder items =
    groups items
        |> List.concatMap
            (\group -> List.filterMap identity [ group.epic ] ++ group.beads)


{-| The ready beads, then the rest, each in the order given.
-}
readyFirst : List Item -> List Item
readyFirst items =
    let
        ( ready, rest ) =
            List.partition .ready items
    in
    ready ++ rest


isEpic : Item -> Bool
isEpic item =
    item.kind == "epic"


{-| The id of the nearest listed epic above a bead, following parents. The ids
already passed are given, so a cycle of parents ends with none.
-}
epicAbove : Dict String Item -> Set String -> Item -> Maybe String
epicAbove listed passed item =
    case Maybe.andThen (\parentId -> Dict.get parentId listed) item.parent of
        Nothing ->
            Nothing

        Just parent ->
            if isEpic parent then
                Just parent.id

            else if Set.member parent.id passed then
                Nothing

            else
                epicAbove listed (Set.insert parent.id passed) parent


{-| Reads the whole reply of GET /api/backlog.
-}
decoder : Decoder Backlog
decoder =
    Decode.map3 Backlog
        (Decode.oneOf [ Decode.field "seq" Decode.int, Decode.succeed 0 ])
        (Decode.oneOf [ Decode.field "workspace" Decode.string, Decode.succeed "" ])
        (Decode.field "projects" (Decode.list projectDecoder))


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
