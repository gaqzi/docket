module Backlog.HoldingList exposing (view)

{-| The list of what holds the backlog back, above the projects: the beads
others wait for and the stuck ones, the standing of each, what waits behind it,
and why a project's
beads could not be read. It words no state and no reason: it shows what docket
sends.
-}

import Html exposing (Html, button, h2, li, p, section, span, text, ul)
import Html.Attributes exposing (attribute, type_)
import Html.Events exposing (onClick)
import Kit.Controls as Controls
import Kit.RichView as RichView
import State.Snapshot.Backlog as Backlog


{-| The list, drawn from the backlog's projects and what docket sent as holding
them back; nothing when the backlog has no project or docket sent no list. An entry
in unfolded shows the beads behind it, and onToggle is a press on its number.
-}
view :
    { projects : List Backlog.Project
    , holding : Maybe (List Backlog.Entry)
    , unfolded : List Backlog.Ref
    , onToggle : Backlog.Ref -> msg
    , onBead : String -> String -> msg
    , onBeadHover : String -> String -> RichView.Anchor -> msg
    , onBeadLeave : msg
    }
    -> Maybe (Html msg)
view config =
    if List.isEmpty config.projects then
        Nothing

    else
        Maybe.map (viewList config) config.holding


viewList :
    { a
        | projects : List Backlog.Project
        , unfolded : List Backlog.Ref
        , onToggle : Backlog.Ref -> msg
        , onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> List Backlog.Entry
    -> Html msg
viewList config entries =
    let
        errors : List String
        errors =
            List.filterMap (failure (List.length config.projects > 1)) config.projects

        ( state, content ) =
            if List.isEmpty entries && List.isEmpty errors then
                ( "empty", [ p [ attribute "data-part" "nothing" ] [ text "Nothing is holding the backlog back." ] ] )

            else
                ( "listed"
                , h2 [] [ text "Holding the backlog back" ]
                    :: List.map (\why -> p [ attribute "data-part" "failure" ] [ text why ]) errors
                    ++ viewEntries config entries
                )
    in
    section [ attribute "data-piece" "holding", attribute "data-state" state ] content


{-| Why a project's beads could not be read, in the project's own sentence.
-}
failure : Bool -> Backlog.Project -> Maybe String
failure named project =
    (case project.error of
        Just why ->
            Just why

        Nothing ->
            project.readyError
    )
        |> Maybe.map
            (\why ->
                if named then
                    project.name ++ ": " ++ why

                else
                    why
            )


viewEntries :
    { a
        | projects : List Backlog.Project
        , unfolded : List Backlog.Ref
        , onToggle : Backlog.Ref -> msg
        , onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> List Backlog.Entry
    -> List (Html msg)
viewEntries config entries =
    case entries of
        [] ->
            []

        first :: rest ->
            let
                named : Bool
                named =
                    List.any (\entry -> entry.project /= first.project) rest
            in
            [ ul [] (List.map (viewEntry config named) entries) ]


viewEntry :
    { a
        | projects : List Backlog.Project
        , unfolded : List Backlog.Ref
        , onToggle : Backlog.Ref -> msg
        , onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> Bool
    -> Backlog.Entry
    -> Html msg
viewEntry config named entry =
    let
        projectName : List (Html msg)
        projectName =
            if named then
                config.projects
                    |> List.filter (\project -> project.project == entry.project)
                    |> List.map (\project -> span [ attribute "data-part" "project" ] [ text ("· " ++ project.name) ])

            else
                []

        ref : Backlog.Ref
        ref =
            { project = entry.project, id = entry.id }

        open : Bool
        open =
            List.member ref config.unfolded

        number : List (Html msg)
        number =
            if List.isEmpty entry.behind then
                []

            else
                [ span [ attribute "data-part" "behind" ]
                    [ text "· "
                    , button
                        [ type_ "button"
                        , attribute "data-part" "unfold"
                        , attribute "aria-expanded" (Controls.boolText open)
                        , onClick (config.onToggle ref)
                        ]
                        [ text (String.fromInt (List.length entry.behind) ++ " behind") ]
                    ]
                ]

        standing : List (Html msg)
        standing =
            case entry.standing of
                Just { state, reason } ->
                    [ span [ attribute "data-part" "standing" ] [ text ("· " ++ state ++ ": " ++ reason) ] ]

                Nothing ->
                    []
    in
    li [ attribute "data-part" "entry", attribute "data-bead" entry.id ]
        (viewId config entry.project entry.id
            :: viewTitle entry.title
            :: projectName
            ++ number
            ++ standing
            ++ Controls.ifElse open (viewRows config entry entry.id) []
        )


{-| The list of the rows under the bead, each with those under it; nothing when
there are none. A row is reached from the entry by what it stands under, so this
ends whatever the rows name.
-}
viewRows :
    { a
        | onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> Backlog.Entry
    -> String
    -> List (Html msg)
viewRows config entry above =
    case List.filter (\row -> row.under == above) entry.behind of
        [] ->
            []

        rows ->
            [ ul [ attribute "data-part" "rows" ] (List.map (viewRow config entry) rows) ]


{-| A bead behind the entry, over the rows under it.
-}
viewRow :
    { a
        | onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> Backlog.Entry
    -> Backlog.Behind
    -> Html msg
viewRow config entry row =
    li [ attribute "data-part" "row", attribute "data-bead" row.id ]
        (viewId config entry.project row.id
            :: viewTitle row.title
            :: viewRows config entry row.id
        )


{-| A bead's id, which opens it.
-}
viewId :
    { a
        | onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> String
    -> String
    -> Html msg
viewId config project beadId =
    span [ attribute "data-part" "id" ]
        [ RichView.beadLink
            { onBead = \id -> config.onBead id project
            , onBeadHover = \id anchor -> config.onBeadHover id project anchor
            , onBeadLeave = config.onBeadLeave
            }
            beadId
            [ text beadId ]
        ]


viewTitle : String -> Html msg
viewTitle title =
    span [ attribute "data-part" "title" ] [ text title ]
