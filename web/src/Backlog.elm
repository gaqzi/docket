module Backlog exposing (Backlog, Item, Project, decoder, empty, encode)

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode


{-| The unclosed beads of the projects docket knows, as the server lists them.
-}
type alias Backlog =
    { projects : List Project
    }


type alias Project =
    { project : String
    , name : String
    , beads : List Item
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


{-| The backlog the page holds before its first read.
-}
empty : Backlog
empty =
    { projects = [] }


{-| Reads the whole reply of GET /api/backlog.
-}
decoder : Decoder Backlog
decoder =
    Decode.map Backlog (Decode.field "projects" (Decode.list projectDecoder))


projectDecoder : Decoder Project
projectDecoder =
    Decode.map3 Project
        (Decode.field "project" Decode.string)
        (Decode.field "name" Decode.string)
        (Decode.field "beads" (Decode.list itemDecoder))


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
    Encode.object [ ( "projects", Encode.list encodeProject backlog.projects ) ]


encodeProject : Project -> Encode.Value
encodeProject project =
    Encode.object
        [ ( "project", Encode.string project.project )
        , ( "name", Encode.string project.name )
        , ( "beads", Encode.list encodeItem project.beads )
        ]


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
            ++ (case item.parent of
                    Just parent ->
                        [ ( "parent", Encode.string parent ) ]

                    Nothing ->
                        []
               )
        )
