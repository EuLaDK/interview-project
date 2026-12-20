-- 正文中的 [REQ-008] 是引用。正式需求只在需求表维护，文档不复制它的描述。
CREATE TABLE app.documents (
    project_id uuid NOT NULL REFERENCES app.projects(id),
    id bigint GENERATED ALWAYS AS IDENTITY,
    title text NOT NULL,
    body text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    PRIMARY KEY (project_id,id)
);

INSERT INTO app.documents(project_id,title,body)
SELECT '00000000-0000-0000-0000-000000000001'::uuid, title, body FROM (VALUES
('产品需求文档','团队成员通过邮件邀请加入项目。邀请链接有明确的有效期，系统应向未加入的成员发送提醒。

01　邀请成员
[REQ-008]
[REQ-012]
[REQ-015]
[REQ-018]

02　进度通知
[REQ-022]'),
('项目角色与权限','负责人维护项目成员和角色。管理员可以审批，成员可以提出变更，查看者可以阅读已授权的项目内容。

审批时应记录操作者、引用版本和执行回执。'),
('界面交互规范','待核实表示仍需人工回答。明确冲突需要说明证据和影响。预览差异时展示原文与拟议内容，批准后更新正式版本。')
) AS sample(title,body);
