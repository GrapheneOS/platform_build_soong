load("@builtin//path.star", "path")
load("@builtin//struct.star", "module")

def __filegroups(ctx, vars):
    return {}

__handlers = {}

def __step_config(ctx, vars, step_config):
    if vars.use_reclient:
        step_config["rules"].extend([
            {
                "name": "g.java.d8",
                "action": "g.java.d8RE",
                "timeout": "20m",
                "use_remote_exec_wrapper": True,
            },
            {
                "name": "g.java.javac",
                "action": "g.java.javacRE",
                "timeout": "20m",
                "use_remote_exec_wrapper": True,
            },
            {
                "name": "g.java.r8",
                "action": "g.java.r8RE",
                "timeout": "20m",
                "use_remote_exec_wrapper": True,
            },
        ])
        return step_config

    java16_actions = [
        "g.java.d8",
        "g.java.d8Inc",
        "g.java.r8",
        "g.java.javac",
        "m.*.metalava",
        "m.*.lint",
        "g.java.kotlinc",
    ]

    default_actions = [
        "g.java.aapt2Compile",
        "g.java.aapt2CompileZip",
        "g.java.aapt2Convert",
        "g.java.aapt2Link",
        "g.java.aapt2LinkAndGen",
        "g.java.jarjar",
        "g.java.kaptStubs",
    ]

    step_config["rules"].extend([
        {
            "name": action_name,
            "action": action_name,
            "remote": True,
            "platform_ref": "java16",
            "timeout": "20m",
            "deps": "none",  # disable remote: failed to get gcc deps: failed to normalize args: unsupported commandline.
        }
        for action_name in java16_actions
    ])
    step_config["rules"].extend([
        {
            "name": action_name,
            "action": action_name,
            "remote": True,
            "platform_ref": "default",
            "timeout": "20m",
            "deps": "none",  # disable remote: failed to get gcc deps: failed to normalize args: unsupported commandline.
        }
        for action_name in default_actions
    ])
    return step_config

java = module(
    "java",
    step_config = __step_config,
    filegroups = __filegroups,
    handlers = __handlers,
)
