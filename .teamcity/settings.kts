import jetbrains.buildServer.configs.kotlin.v2019_2.*
import jetbrains.buildServer.configs.kotlin.v2019_2.buildSteps.script
import jetbrains.buildServer.configs.kotlin.v2019_2.triggers.vcs

version = "2025.07"


project {
    description = "CI for go_cli_template"

    buildType(Build)
}

object Build : BuildType({
    name = "Build & Test (Linux/amd64)"

    params {
        // set by TeamCity or override
        param("env.GOFLAGS", "-mod=mod")
        param("app.name", "cli_app")
        param("build.version", "%build.number%")
    }

    artifactRules = "dist => dist"

    vcs {
        root(DslContext.settingsRoot)
        cleanCheckout = true
    }

    steps {
        script {
            name = "Setup Go"
            scriptContent = """
                set -e
                go version
                go env
            """.trimIndent()
        }
        script {
            name = "Dependencies"
            scriptContent = """
                set -e
                go mod tidy
                go vet ./...
            """.trimIndent()
        }
        script {
            name = "Tests"
            scriptContent = """
                set -e
                go test -race -count=1 ./...
            """.trimIndent()
        }
        script {
            name = "Build linux/amd64"
            scriptContent = """
                set -e
                mkdir -p dist
                export GOOS=linux
                export GOARCH=amd64
                export CGO_ENABLED=0
                LDFLAGS="-X 'scm.dev.dsherwin.net/dsherwin/go_cli_template/cmd/app/consts.Version=%build.version%' \
                         -X 'scm.dev.dsherwin.net/dsherwin/go_cli_template/cmd/app/consts.Commit=%build.vcs.number%' \
                         -X 'scm.dev.dsherwin.net/dsherwin/go_cli_template/cmd/app/consts.BuildDate=$(date)'"
                go build -ldflags "${'$'}LDFLAGS" -o dist/%app.name% ./cmd
            """.trimIndent()
        }
    }

    requirements {
        contains("teamcity.agent.jvm.os.name", "Linux")
    }
})
